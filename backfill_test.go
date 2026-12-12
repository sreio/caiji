package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestBackfillPauseResumeAndDeltas(t *testing.T) {
	dir := t.TempDir()
	s, e := openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.controlBackfill("start"); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("UPDATE backfill SET state='done' WHERE game!='ssq'"); e != nil {
		t.Fatal(e)
	}
	rows := []Draw{
		{Game: "ssq", Issue: "2026025", Date: "2026-03-08", Front: []int{1, 2, 3, 4, 5, 6}, Back: []int{7}},
		{Game: "ssq", Issue: "2026024", Date: "2026-03-05", Front: []int{1, 2, 3, 4, 5, 7}, Back: []int{8}},
	}
	load := func(_ context.Context, game string, n int) (*feedPage, error) {
		if game != "ssq" || n < 1 || n > 2 {
			t.Fatalf("意外请求 %s %d", game, n)
		}
		return &feedPage{PageNo: n, PageSize: 1, Total: 2, Draws: rows[n-1 : n]}, nil
	}
	if _, e = s.importDraws(rows[:1]); e != nil {
		t.Fatal(e)
	}
	first, e := s.history("ssq", 0)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.backfillStep(t.Context(), 100, load); e != nil {
		t.Fatal(e)
	}
	if e = s.controlBackfill("start"); e != nil {
		t.Fatal(e)
	}
	if e = s.backfillStep(t.Context(), 105, func(ctx context.Context, game string, page int) (*feedPage, error) {
		if e = s.controlBackfill("pause"); e != nil {
			t.Fatal(e)
		}
		return load(ctx, game, page)
	}); e != nil {
		t.Fatal(e)
	}
	s.db.Close()
	s, e = openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.db.Close()
	jobs, e := s.backfillStatus()
	if e != nil || len(jobs) != 5 || jobs[0].State != "paused" || jobs[0].Page != 1 || jobs[0].Changed != 0 {
		t.Fatal(jobs, e)
	}
	if e = s.controlBackfill("resume"); e != nil {
		t.Fatal(e)
	}
	if e = s.backfillStep(t.Context(), 110, load); e != nil {
		t.Fatal(e)
	}
	jobs, e = s.backfillStatus()
	if e != nil || jobs[0].State != "done" || jobs[0].Page != 2 || jobs[0].Changed != 1 {
		t.Fatal(jobs, e)
	}
	delta, e := s.history("ssq", first.(obj)["cursor"].(int64))
	if e != nil {
		t.Fatal(e)
	}
	a := delta.(obj)["list"].([]json.RawMessage)
	if len(a) != 1 || !bytes.Contains(a[0], []byte("2026024")) {
		t.Fatal("增量同步遗漏或重复")
	}
	if e = s.controlBackfill("rescan"); e != nil {
		t.Fatal(e)
	}
	jobs, _ = s.backfillStatus()
	if len(jobs) != 5 || jobs[0].Page != 0 || jobs[1].State != "running" {
		t.Fatal(jobs)
	}
}

func TestBackfillRetry(t *testing.T) {
	s := storeForTest(t)
	if e := s.controlBackfill("start"); e != nil {
		t.Fatal(e)
	}
	fail := func(ctx context.Context, game string, n int) (*feedPage, error) {
		if n != 1 {
			t.Fatal("失败时不应跳页")
		}
		return nil, errors.New("测试超时")
	}
	for _, now := range []int64{100, 105} {
		if e := s.backfillStep(t.Context(), now, fail); e != nil {
			t.Fatal(e)
		}
	}
	a, _ := s.backfillStatus()
	if a[0].Due != 160 || a[1].Due != 165 || a[0].Page != 0 {
		t.Fatal(a)
	}
	if _, e := s.db.Exec("UPDATE backfill SET state='done' WHERE game<>'ssq'"); e != nil {
		t.Fatal(e)
	}
	for _, now := range []int64{120, 160, 460, 1360} {
		if e := s.backfillStep(t.Context(), now, fail); e != nil {
			t.Fatal(e)
		}
	}
	a, _ = s.backfillStatus()
	if a[0].State != "failed" || a[0].Attempts != 4 || a[0].Page != 0 {
		t.Fatal(a)
	}
	if e := s.controlBackfill("resume"); e != nil {
		t.Fatal(e)
	}
	a, _ = s.backfillStatus()
	if a[0].State != "running" || a[0].Attempts != 0 || a[1].State != "done" {
		t.Fatal(a)
	}
}

func TestBackfillFull(t *testing.T) {
	if os.Getenv("CAIJI_FULL_TEST") != "1" {
		t.Skip("按需模拟全量补档")
	}
	s := storeForTest(t)
	if e := s.controlBackfill("start"); e != nil {
		t.Fatal(e)
	}
	totals := map[string]int{"ssq": 2100, "dlt": 2959, "fc3d": 4836, "pl3": 7806, "pl5": 7806}
	requests := map[string]int{}
	load := func(_ context.Context, game string, n int) (*feedPage, error) {
		requests[game]++
		if n != requests[game] || (n-1)*30 >= totals[game] {
			t.Fatalf("%s 第 %d 页请求顺序不正确", game, n)
		}
		g := games[game]
		p := &feedPage{PageNo: n, PageSize: 30, Total: totals[game]}
		for i := (n - 1) * 30; i < min(n*30, p.Total); i++ {
			date := time.Date(2025, 12, 31-i, 0, 0, 0, 0, cn)
			issue := fmt.Sprintf("%04d%03d", date.Year(), date.YearDay())
			p.Draws = append(p.Draws, Draw{Game: game, Issue: issue[7-g.Digits:], Date: date.Format(time.DateOnly), Front: []int{1, 2, 3, 4, 5, 6}[:g.Front], Back: []int{1, 2}[:g.Back]})
		}
		return p, nil
	}
	// 做完最后一页再多调一次，确保已停止请求。
	for i := range 854 {
		if e := s.backfillStep(t.Context(), int64(100+i*5), load); e != nil {
			t.Fatal(e)
		}
	}
	jobs, e := s.backfillStatus()
	if e != nil || len(jobs) != 5 {
		t.Fatal(jobs, e)
	}
	for _, j := range jobs {
		if j.State != "done" || j.Page != (totals[j.Game]+29)/30 || j.Pages != j.Page || j.Changed != totals[j.Game] {
			t.Fatal(j)
		}
		h, err := s.history(j.Game, 0)
		if err != nil || len(h.(obj)["list"].([]json.RawMessage)) != totals[j.Game] {
			t.Fatal("完整历史查询与入库数量不符", j.Game, err)
		}
		t.Log(j.Game, j.Pages, j.Changed)
	}
}

// 公开数据通过独立目录验证，不连接个人票夹。
func TestLiveArchiveEdges(t *testing.T) {
	if os.Getenv("CAIJI_LIVE") != "1" {
		t.Skip("按需访问公开接口")
	}
	s := storeForTest(t)
	for _, game := range []string{"ssq", "dlt", "fc3d", "pl3", "pl5"} {
		p, e := fetch(t.Context(), game, 1)
		if e != nil {
			t.Error(game, e)
			continue
		}
		last := (p.Total + 29) / 30
		time.Sleep(3 * time.Second)
		end, e := fetch(t.Context(), game, last)
		if e != nil {
			t.Error(game, last, e)
			continue
		}
		if _, e = s.importDraws(end.Draws); e != nil {
			t.Fatal(e)
		}
		t.Log(game, p.Total, last, len(end.Draws), end.Draws[len(end.Draws)-1].Issue)
		time.Sleep(3 * time.Second)
	}
}
