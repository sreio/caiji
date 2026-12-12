package main

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"golang.org/x/crypto/bcrypt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var identifier = regexp.MustCompile("^[a-zA-Z0-9_-]{12,80}$")

type obj map[string]any

func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func bad(w http.ResponseWriter, n int, msg string) { respond(w, n, obj{"error": msg}) }
func read(r *http.Request, p any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 8<<20))
	if dec.Decode(p) != nil || dec.Decode(&struct{}{}) != io.EOF {
		return invalid
	}
	return nil
}
func sessionID(r *http.Request) []byte {
	c, e := r.Cookie("caiji")
	if e != nil {
		return nil
	}
	h := sha256.Sum256([]byte(c.Value))
	return h[:]
}
func (s *Server) login(w http.ResponseWriter, r *http.Request, setup bool) error {
	var req struct{ Password, Device string }
	if e := read(r, &req); e != nil {
		return e
	}
	if len(req.Password) < 10 || len(req.Password) > 72 || len(req.Device) > 80 {
		return errors.New("密码长度需为 10–72 字节")
	}
	if setup && !s.local {
		return errors.New("请先在仅监听本机的服务上完成初始化")
	}
	s.lock.Lock()
	cutoff := time.Now().Add(-time.Minute)
	for len(s.attempts) > 0 && s.attempts[0].Before(cutoff) {
		s.attempts = s.attempts[1:]
	}
	if len(s.attempts) >= 12 {
		s.lock.Unlock()
		return errors.New("尝试频繁，请一分钟后再试")
	}
	s.attempts = append(s.attempts, time.Now())
	s.lock.Unlock()
	if setup {
		hash, e := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if e != nil {
			return e
		}
		if _, e = s.db.Exec("INSERT INTO owner VALUES (1,?)", hash); e != nil {
			return errors.New("已有账户，请登录")
		}
	} else {
		var hash []byte
		if e := s.db.QueryRow("SELECT hash FROM owner WHERE id=1").Scan(&hash); e != nil || bcrypt.CompareHashAndPassword(hash, []byte(req.Password)) != nil {
			return errors.New("密码错误或尚未初始化")
		}
	}
	key := make([]byte, 32)
	if _, e := rand.Read(key); e != nil {
		return e
	}
	val := base64.RawURLEncoding.EncodeToString(key)
	id := sha256.Sum256([]byte(val))
	now := time.Now().Unix()
	if _, e := s.db.Exec("INSERT INTO sessions VALUES(?,?,?)", id[:], now, req.Device); e != nil {
		return e
	}
	s.db.Exec("DELETE FROM sessions WHERE created < ?", now-7*86400)
	s.db.Exec("UPDATE changes SET private=private+1")
	http.SetCookie(w, &http.Cookie{Name: "caiji", Value: val, Path: "/api", HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https", MaxAge: 7 * 86400})
	return nil
}
func (s *Server) api(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.Header.Get("X-Caiji") != "1" || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		bad(w, 403, "仅接受应用内请求")
		return
	}
	if s.local {
		h, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			h = r.Host
		}
		if h != "localhost" && !net.ParseIP(h).IsLoopback() {
			bad(w, 403, "服务仅限本机")
			return
		}
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/")
	var initialized, authed bool
	e := s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM owner), EXISTS(SELECT 1 FROM sessions WHERE id=? AND created>?)", sessionID(r), time.Now().Unix()-7*86400).Scan(&initialized, &authed)
	if e != nil {
		bad(w, 500, "无法读取本地资料")
		return
	}
	var value any = obj{"ok": true}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
	switch path {
	case "setup", "login":
		e = s.login(w, r, path == "setup")
	case "status":
		var pub, priv int64
		e = s.db.QueryRow("SELECT public,private FROM changes").Scan(&pub, &priv)
		status := obj{"ready": initialized, "local": s.local, "account": authed, "public": pub, "private": when(authed, priv, 0), "today": today(), "protocol": 1}
		if authed && e == nil {
			status["backfill"], e = s.backfillStatus()
		}
		value = status
	case "draws":
		var q struct {
			Game  string
			Since int64
		}
		if read(r, &q) != nil || games[q.Game].Name == "" || q.Since < 0 {
			e = invalid
			break
		}
		value, e = s.history(q.Game, q.Since)
	case "study":
		var q Study
		if read(r, &q) != nil {
			e = invalid
			break
		}
		value, e = s.study(q)
	case "check":
		var t Ticket
		if read(r, &t) != nil {
			e = invalid
			break
		}
		if e = t.validate(true); e != nil {
			break
		}
		var tx *sql.Tx
		tx, e = s.db.Begin()
		if e != nil {
			break
		}
		defer tx.Rollback()
		value, e = outcomes(tx, t)
	default:
		if !authed {
			bad(w, 401, "请登录后再试")
			return
		}
		value, e = s.personal(r, path)
	}
	if e != nil {
		status := 400
		if errors.Is(e, stale) {
			status = 409
		}
		msg := e.Error()
		if strings.Contains(msg, "SQL") || strings.Contains(msg, "sqlite") || strings.Contains(msg, "database") {
			msg = "数据库操作失败，原始记录未被覆盖"
		}
		bad(w, status, msg)
		return
	}
	respond(w, 200, value)
}

type StudyRow struct {
	Issue string
	Rev   int
	Line  Line
}
type Study struct {
	Game string
	Rows []StudyRow
}
type StudyResult struct {
	Level  string
	Amount int64
	Rule   string
}

// 实验只读取按版本匹配的公告，始终按单式一倍核对，不创建真实票据。
func (s *Server) study(q Study) ([]StudyResult, error) {
	g, ok := games[q.Game]
	if !ok || len(q.Rows) == 0 || len(q.Rows) > 500 {
		return nil, invalid
	}
	tx, e := s.db.Begin()
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	res := make([]StudyResult, 0, len(q.Rows))
	for _, r := range q.Rows {
		if !issueOK(q.Game, r.Issue) || !r.Line.valid(g) || r.Line.Mode != "single" || r.Line.count(g) != 1 {
			return nil, invalid
		}
		draw, e := getDraw(tx, q.Game, r.Issue)
		if e != nil {
			return nil, e
		}
		if draw == nil || draw.Rev != r.Rev || draw.Pending != nil {
			return nil, errors.New("实验期间公告发生变化，请刷新档案后重试")
		}
		o := check(Ticket{Game: q.Game, Lines: []Line{r.Line}, Multiple: 1}, r.Issue, draw)
		v := StudyResult{Level: "未中奖", Rule: o.Rule}
		if o.Reason != "" {
			v.Level = "待复核"
			v.Amount = -1
		} else if o.Won {
			v.Level = o.Lines[0].Hits[0].Level
			v.Amount = when(o.Partial, int64(-1), o.Cents)
		}
		res = append(res, v)
	}
	return res, nil
}
func (s *Server) history(game string, since int64) (any, error) {
	tx, e := s.db.Begin()
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	// 修订记录只追加。补档期间仅传送游标之后发生变化的期次。
	var cursor int64
	if e = tx.QueryRow("SELECT COALESCE(MAX(rowid),0) FROM revisions").Scan(&cursor); e != nil {
		return nil, e
	}
	var rows *sql.Rows
	full := since == 0 || since > cursor
	if full {
		rows, e = tx.Query("SELECT body FROM draws WHERE game=? ORDER BY issue DESC", game)
	} else {
		rows, e = tx.Query("SELECT body FROM draws WHERE game=? AND issue IN (SELECT issue FROM revisions WHERE rowid>? AND game=?) ORDER BY issue DESC", game, since, game)
	}
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	list := []json.RawMessage{}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return nil, e
		}
		list = append(list, raw)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	var last int64
	var msg string
	if e = tx.QueryRow("SELECT last,error FROM sources WHERE game=?", game).Scan(&last, &msg); e != nil && !errors.Is(e, sql.ErrNoRows) {
		return nil, e
	}
	out := obj{"list": list, "last": last, "error": msg, "cursor": cursor, "full": full}
	if game == "dlt" {
		out["campaigns"] = campaigns
	}
	return out, nil
}
func (s *Server) personal(r *http.Request, path string) (any, error) {
	yes := obj{"ok": true}
	switch path {
	case "backfill":
		var q struct{ Action string }
		if read(r, &q) != nil {
			return nil, invalid
		}
		return yes, s.controlBackfill(q.Action)
	case "resolve":
		var q Resolution
		if read(r, &q) != nil || !issueOK(q.Game, q.Issue) || q.Accept == nil {
			return nil, invalid
		}
		_, e := s.writeDraws(nil, &q)
		return yes, e
	case "logout":
		_, e := s.db.Exec("DELETE FROM sessions WHERE id=?", sessionID(r))
		if e == nil {
			_, e = s.db.Exec("UPDATE changes SET private=private+1")
		}
		return yes, e
	case "revoke":
		var q struct{ Device int64 }
		if read(r, &q) != nil {
			return nil, invalid
		}
		_, e := s.db.Exec("DELETE FROM sessions WHERE rowid=? AND id<>?", q.Device, sessionID(r))
		if e == nil {
			_, e = s.db.Exec("UPDATE changes SET private=private+1")
		}
		return yes, e
	case "save":
		var batch []Mutation
		if read(r, &batch) != nil {
			return nil, invalid
		}
		return yes, s.save(batch)
	case "seen":
		_, e := s.db.Exec("UPDATE notices SET seen=1")
		if e == nil {
			_, e = s.db.Exec("UPDATE changes SET private=private+1")
		}
		return yes, e
	case "sync":
		var q struct {
			Game string
			Page int
		}
		if read(r, &q) != nil {
			return nil, invalid
		}
		n, e := s.refresh(r.Context(), q.Game, q.Page)
		return obj{"changed": n}, e
	case "state":
		tx, e := s.db.Begin()
		if e != nil {
			return nil, e
		}
		defer tx.Rollback()
		items, e := snapshot(tx)
		if e != nil {
			return nil, e
		}
		notes := []obj{}
		rows, e := tx.Query("SELECT at,content,seen FROM notices ORDER BY id DESC LIMIT 50")
		if e != nil {
			return nil, e
		}
		for rows.Next() {
			var at int64
			var c string
			var read bool
			if e = rows.Scan(&at, &c, &read); e != nil {
				return nil, e
			}
			notes = append(notes, obj{"at": at, "content": c, "seen": read})
		}
		if e = rows.Err(); e != nil {
			return nil, e
		}
		devices := []obj{}
		rows, e = tx.Query("SELECT rowid,created,device,id=? FROM sessions WHERE created>? ORDER BY created DESC", sessionID(r), time.Now().Unix()-7*86400)
		if e != nil {
			return nil, e
		}
		for rows.Next() {
			var at, id int64
			var name string
			var me bool
			if e = rows.Scan(&id, &at, &name, &me); e != nil {
				return nil, e
			}
			devices = append(devices, obj{"id": id, "at": at, "name": name, "me": me})
		}
		return obj{"items": items, "notes": notes, "devices": devices}, rows.Err()
	case "versions":
		var q struct{ Game, Issue, ID string }
		if read(r, &q) != nil {
			return nil, invalid
		}
		var rows *sql.Rows
		var e error
		if q.ID != "" {
			rows, e = s.db.Query("SELECT body,version,at FROM edits WHERE id=? ORDER BY version DESC", q.ID)
		} else {
			rows, e = s.db.Query("SELECT body,rev,at FROM revisions WHERE game=? AND issue=? ORDER BY rev DESC", q.Game, q.Issue)
		}
		if e != nil {
			return nil, e
		}
		defer rows.Close()
		a := []obj{}
		for rows.Next() {
			var b []byte
			var rev int
			var at int64
			if e = rows.Scan(&b, &rev, &at); e != nil {
				return nil, e
			}
			a = append(a, obj{"version": rev, "at": at, "body": json.RawMessage(b)})
		}
		return a, rows.Err()
	}
	return nil, invalid
}
