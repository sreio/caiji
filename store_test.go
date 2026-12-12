package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func storeForTest(t *testing.T) *Server {
	t.Helper()
	s, e := openStore(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.db.Close() })
	return s
}
func sampleTicket() Ticket {
	return Ticket{Game: "ssq", Date: "2026-03-07", Issues: []string{"2026025", "2026026"}, Multiple: 1, Cost: 800, Receipts: []Receipt{{Date: "2026-04-01", Amount: 1000}}, Lines: []Line{
		{"single", []int{2, 7, 11, 18, 24, 31}, []int{9}, []int{}, []int{}},
		{"single", []int{1, 3, 5, 8, 12, 13}, []int{10}, []int{}, []int{}},
	}}
}
func storeItem(t *testing.T, s *Server) Item {
	t.Helper()
	tx, e := s.db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	list, e := snapshot(tx)
	if e != nil || len(list) != 1 {
		t.Fatalf("记录数量 %d 错误 %v", len(list), e)
	}
	return list[0]
}
func mutation() Mutation {
	body, _ := json.Marshal(sampleTicket())
	return Mutation{ID: "ticket_id_0001", Request: "request_id_0001", Kind: "ticket", Body: body}
}
func TestPurchaseRecheckAndRecovery(t *testing.T) {
	s := storeForTest(t)
	m := mutation()
	if e := s.save([]Mutation{m, m}); e != nil {
		t.Fatal(e)
	}
	item := storeItem(t, s)
	if item.Version != 1 || item.Results[0].Reason == "" || item.Results[0].Won {
		t.Fatal("公告缺失不能给结论")
	}
	d := Draw{Game: "ssq", Issue: "2026025", Date: "2026-03-08", Front: []int{2, 7, 11, 18, 27, 30}, Back: []int{6}, Prizes: []Prize{{"五等奖", "", 1000}, {"四等奖", "", 20000}}}
	if _, e := s.importDraws([]Draw{d, {}}); e == nil {
		t.Fatal("异常批次未回滚")
	}
	if storeItem(t, s).Results[0].Draw != nil {
		t.Fatal("回滚失败")
	}
	if n, e := s.importDraws([]Draw{d, d}); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	item = storeItem(t, s)
	if !item.Results[0].Won || item.Results[0].Cents != 1000 || item.Results[1].Reason == "" {
		t.Fatal("多期或多注核对异常")
	}
	d.Front[5] = 31
	if n, e := s.importDraws([]Draw{d, d}); n != 1 || e != nil {
		t.Fatal(n, e)
	}
	item = storeItem(t, s)
	if item.Results[0].Draw.Pending == nil || item.Results[0].Won || item.Results[0].Reason == "" {
		t.Fatal("冲突应暂停核对")
	}
	yes := true
	q := &Resolution{Game: d.Game, Issue: d.Issue, Rev: 1, Accept: &yes}
	if _, e := s.writeDraws(nil, q); !errors.Is(e, stale) {
		t.Fatal("旧版不应覆盖新资料")
	}
	q.Rev = 2
	if _, e := s.writeDraws(nil, q); e != nil {
		t.Fatal(e)
	}
	item = storeItem(t, s)
	if item.Results[0].Cents != 20000 || item.Version != 1 || !bytes.Equal(item.Body, m.Body) {
		t.Fatal("重算未生效或改变实收")
	}
	var revisions int
	if e := s.db.QueryRow("SELECT count(*) FROM revisions").Scan(&revisions); e != nil || revisions != 3 {
		t.Fatal("公告历史不完整")
	}
	folder := t.TempDir()
	file := filepath.Join(folder, "caiji.sqlite")
	if e := s.backup(file); e != nil {
		t.Fatal(e)
	}
	if s.backup(file) == nil {
		t.Fatal("不能覆盖备份")
	}
	copyDB, e := openStore(folder)
	if e != nil {
		t.Fatal(e)
	}
	defer copyDB.db.Close()
	saved := storeItem(t, copyDB)
	if !bytes.Equal(item.Body, saved.Body) || saved.Results[0].Cents != 20000 {
		t.Fatal("恢复不完整")
	}
}
func TestConcurrentWrites(t *testing.T) {
	s := storeForTest(t)
	m := mutation()
	if e := s.save([]Mutation{m}); e != nil {
		t.Fatal(e)
	}
	x := sampleTicket()
	x.Deleted = true
	m.Body, _ = json.Marshal(x)
	if !errors.Is(s.save([]Mutation{m}), stale) {
		t.Fatal("同一请求标识不可改内容")
	}
	m.Request = "request_id_0002"
	m.Version = 1
	if e := s.save([]Mutation{m}); e != nil {
		t.Fatal(e)
	}
	second := mutation()
	second.Version = 1
	second.Request = "request_id_0003"
	duplicate := mutation()
	duplicate.ID = "ticket_id_0002"
	duplicate.Request = "request_id_0004"
	if !errors.Is(s.save([]Mutation{duplicate, second}), stale) {
		t.Fatal("冲突应整批拒绝")
	}
	if storeItem(t, s).Results != nil {
		t.Fatal("不能恢复他端删除的记录")
	}
}

func TestStudyUsesArchivedRulesWithoutPurchases(t *testing.T) {
	s := storeForTest(t)
	d := Draw{Game: "ssq", Issue: "2026025", Date: "2026-03-08", Front: []int{2, 7, 11, 18, 27, 30}, Back: []int{6}, Prizes: []Prize{{"五等奖", "", 1000}}}
	if _, e := s.importDraws([]Draw{d}); e != nil {
		t.Fatal(e)
	}
	q := Study{Game: d.Game, Rows: []StudyRow{{d.Issue, 1, sampleTicket().Lines[0]}}}
	res, e := s.study(q)
	if e != nil || len(res) != 1 || res[0].Level != "五等奖" || res[0].Amount != 1000 {
		t.Fatal(res, e)
	}
	d.Front[5] = 31
	if _, e = s.importDraws([]Draw{d}); e != nil {
		t.Fatal(e)
	}
	if _, e = s.study(q); e == nil {
		t.Fatal("过期实验不能使用新公告核对")
	}
	no := false
	if _, e = s.writeDraws(nil, &Resolution{d.Game, d.Issue, 2, &no}); e != nil {
		t.Fatal(e)
	}
	if n, e := s.importDraws([]Draw{d}); n != 0 || e != nil {
		t.Fatal("已驳回的同一公告被重复导入")
	}
	q.Rows[0].Rev = 3
	res, e = s.study(q)
	if e != nil || res[0].Level != "五等奖" {
		t.Fatal("保留原公告后计算错误")
	}
	var n int
	if e = s.db.QueryRow("SELECT count(*) FROM items").Scan(&n); e != nil || n != 0 {
		t.Fatal("实验不应写票夹")
	}
}

func TestInvalidPersonalImports(t *testing.T) {
	s := storeForTest(t)
	bad := sampleTicket()
	bad.Receipts = nil
	m := mutation()
	m.Body, _ = json.Marshal(bad)
	if s.save([]Mutation{m}) == nil {
		t.Fatal("拒绝不完整的个人记录")
	}
	m.Kind = "report"
	m.Body, _ = json.Marshal(obj{"Game": "pl5", "Title": "无效报告", "Text": "{}"})
	if s.save([]Mutation{m}) == nil {
		t.Fatal("拒绝损坏的报告")
	}
}
func TestOfflineArchive(t *testing.T) {
	s := storeForTest(t)
	if e := s.seed(); e != nil {
		t.Fatal(e)
	}
	if e := s.seed(); e != nil {
		t.Fatal(e)
	}
	for game := range games {
		var count int
		if e := s.db.QueryRow("SELECT count(*) FROM draws WHERE game=?", game).Scan(&count); e != nil || count != 120 {
			t.Errorf("%s %d %v", game, count, e)
		}
	}
}
func TestPersonalAccess(t *testing.T) {
	s := storeForTest(t)
	call := func(path string, body any, cookie *http.Cookie, code int) *http.Cookie {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", "http://127.0.0.1/api/"+path, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Caiji", "1")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		s.handler().ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s 返回 %d", path, w.Code)
		}
		if cookies := w.Result().Cookies(); len(cookies) > 0 {
			return cookies[0]
		}
		return nil
	}
	key := make([]byte, 20)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	auth := obj{"Password": hex.EncodeToString(key), "Device": "temporary"}
	call("state", nil, nil, 401)
	s.local = false
	call("setup", auth, nil, 400)
	s.local = true
	c := call("setup", auth, nil, 200)
	if c == nil || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Fatal("会话属性错误")
	}
	call("setup", auth, nil, 400)
	other := call("login", auth, nil, 200)
	call("save", []Mutation{mutation()}, c, 200)
	call("state", nil, other, 200)
	call("revoke", obj{"Device": 2}, c, 200)
	call("state", nil, other, 401)
	call("logout", nil, c, 200)
	call("state", nil, c, 401)
}
