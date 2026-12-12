package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

type Server struct {
	db       *sql.DB
	lock     sync.Mutex
	updating map[string]bool
	attempts []time.Time
	local    bool
}

var stale = errors.New("记录已在另一台设备修改。请复制当前内容后重新加载最新版本")
var invalid = errors.New("请求内容不符合要求")

func openStore(dir string) (*Server, error) {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	db, e := sql.Open("sqlite", filepath.Join(dir, "caiji.sqlite"))
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	_, e = db.Exec(`
 PRAGMA busy_timeout=8000;
 PRAGMA journal_mode=WAL;
 PRAGMA synchronous=FULL;
 CREATE TABLE IF NOT EXISTS owner(id INTEGER PRIMARY KEY CHECK(id=1),hash BLOB NOT NULL);
 CREATE TABLE IF NOT EXISTS sessions(id BLOB PRIMARY KEY,created INTEGER,device TEXT);
 CREATE TABLE IF NOT EXISTS draws(game TEXT,issue TEXT,body TEXT,rev INTEGER,PRIMARY KEY(game,issue));
 CREATE TABLE IF NOT EXISTS revisions(game TEXT,issue TEXT,body TEXT,rev INTEGER,at INTEGER,PRIMARY KEY(game,issue,rev));
 CREATE TABLE IF NOT EXISTS sources(game TEXT PRIMARY KEY,last INTEGER,error TEXT);
 CREATE TABLE IF NOT EXISTS backfill(
 game TEXT PRIMARY KEY, state TEXT NOT NULL, page INTEGER DEFAULT 0, pages INTEGER DEFAULT 0,
 oldest TEXT DEFAULT '',changed INTEGER DEFAULT 0,attempts INTEGER DEFAULT 0,due INTEGER DEFAULT 0,error TEXT DEFAULT '');
 CREATE TABLE IF NOT EXISTS items(id TEXT PRIMARY KEY,kind TEXT,version INTEGER,body TEXT,at INTEGER);
 CREATE TABLE IF NOT EXISTS edits(id TEXT,version INTEGER,body TEXT,at INTEGER,PRIMARY KEY(id,version));
 CREATE TABLE IF NOT EXISTS requests(id TEXT PRIMARY KEY,hash BLOB);
 CREATE TABLE IF NOT EXISTS notices(id INTEGER PRIMARY KEY AUTOINCREMENT,at INTEGER,content TEXT,seen INTEGER DEFAULT 0);
 CREATE TABLE IF NOT EXISTS changes(seq INTEGER PRIMARY KEY,public INTEGER,private INTEGER);
 INSERT OR IGNORE INTO changes VALUES(1,0,0);
 `)
	if e != nil {
		db.Close()
		return nil, e
	}
	return &Server{db: db, updating: map[string]bool{}, local: true}, nil
}
func getDraw(tx *sql.Tx, game, issue string) (*Draw, error) {
	var d Draw
	var b []byte
	err := tx.QueryRow("SELECT body FROM draws WHERE game=? AND issue=?", game, issue).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(b, &d); err != nil {
		return nil, err
	}
	return &d, nil
}
func outcomes(tx *sql.Tx, t Ticket) ([]Outcome, error) {
	out := []Outcome{}
	for _, issue := range t.Issues {
		d, e := getDraw(tx, t.Game, issue)
		if e != nil {
			return nil, e
		}
		out = append(out, check(t, issue, d))
	}
	return out, nil
}

func notify(tx *sql.Tx, msg string) error {
	_, e := tx.Exec("INSERT INTO notices(at,content) VALUES(?,?)", time.Now().Unix(), msg)
	return e
}

type Resolution struct {
	Game, Issue string
	Rev         int
	Accept      *bool
}

func (d Draw) identity() string {
	return fmt.Sprintf("%s %v %v", d.Date, d.Front, d.Back)
}

func (s *Server) importDraws(ds []Draw) (int, error) {
	return s.writeDraws(ds, nil)
}

func (s *Server) writeDraws(ds []Draw, decision *Resolution) (int, error) {
	tx, e := s.db.Begin()
	if e != nil {
		return 0, e
	}
	defer tx.Rollback()
	n, e := writeDrawsTx(tx, ds, decision)
	if e != nil {
		return 0, e
	}
	return n, tx.Commit()
}

func writeDrawsTx(tx *sql.Tx, ds []Draw, decision *Resolution) (int, error) {
	if decision != nil {
		old, e := getDraw(tx, decision.Game, decision.Issue)
		if e != nil {
			return 0, e
		}
		if old == nil || old.Pending == nil || old.Rev != decision.Rev || decision.Accept == nil {
			return 0, stale
		}
		d := *old
		if *decision.Accept {
			d = *old.Pending
		} else {
			d.Declined = d.Pending.identity()
			d.Pending = nil
		}
		ds = []Draw{d}
	}
	affected := map[string][]Ticket{}
	rows, e := tx.Query("SELECT body FROM items WHERE kind='ticket'")
	if e != nil {
		return 0, e
	}
	for rows.Next() {
		var t Ticket
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return 0, e
		}
		if e = json.Unmarshal(raw, &t); e != nil {
			return 0, e
		}
		if !t.Deleted {
			for _, iss := range t.Issues {
				k := t.Game + iss
				affected[k] = append(affected[k], t)
			}
		}
	}
	if e = rows.Err(); e != nil {
		return 0, e
	}
	rows.Close()
	n := 0
	private := 0
	for _, d := range ds {
		if !d.valid() {
			return 0, invalid
		}
		old, e := getDraw(tx, d.Game, d.Issue)
		if e != nil {
			return 0, e
		}
		d.Rev = 1
		if old != nil {
			d.Rev = old.Rev
			if decision == nil && old.identity() != d.identity() {
				if old.Declined == d.identity() {
					continue
				}
				next := d
				next.Rev = 0
				d = *old
				d.Pending = &next
			} else if decision == nil {
				d.Declined = old.Declined
				d.Pending = old.Pending
				if len(d.Prizes) == 0 {
					d.Prizes = old.Prizes
				}
				if d.Special == "" && old.Special == "yes" {
					d.Special = old.Special
					for _, p := range old.Prizes {
						if p.Level == "福运奖" && !slices.ContainsFunc(d.Prizes, func(v Prize) bool { return v.Level == "福运奖" }) {
							d.Prizes = append(d.Prizes, p)
						}
					}
				}
			}
			a, _ := json.Marshal(old)
			b, _ := json.Marshal(d)
			if string(a) == string(b) {
				continue
			}
			d.Rev++
		}
		b, e := json.Marshal(d)
		if e != nil {
			return 0, e
		}
		_, e = tx.Exec("INSERT OR REPLACE INTO draws VALUES(?,?,?,?)", d.Game, d.Issue, string(b), d.Rev)
		if e != nil {
			return 0, e
		}
		_, e = tx.Exec("INSERT INTO revisions VALUES(?,?,?,?,?)", d.Game, d.Issue, string(b), d.Rev, time.Now().Unix())
		if e != nil {
			return 0, e
		}
		n++
		tickets := affected[d.Game+d.Issue]
		if len(tickets) > 0 || d.Pending != nil {
			private = 1
		}
		if d.Pending != nil {
			if e = notify(tx, fmt.Sprintf("%s %s 期公告冲突，请到开奖大厅复核", games[d.Game].Name, d.Issue)); e != nil {
				return 0, e
			}
		} else if len(tickets) > 0 {
			matched, review := 0, 0
			for _, t := range tickets {
				o := check(t, d.Issue, &d)
				if o.Won {
					matched++
				}
				if o.Reason != "" {
					review++
				}
			}
			msg := fmt.Sprintf("%s %s 期%s · %d 张票，%d 张命中，%d 张待复核", games[d.Game].Name, d.Issue, when(old == nil, "已开奖", "资料已更新"), len(tickets), matched, review)
			if e = notify(tx, msg); e != nil {
				return 0, e
			}
		}
	}
	if n > 0 {
		if _, e = tx.Exec("UPDATE changes SET public=public+1,private=private+? ", private); e != nil {
			return 0, e
		}
	}
	return n, nil
}

type Item struct {
	ID, Kind string
	Version  int
	Body     json.RawMessage
	At       int64
	Results  []Outcome
}
type Mutation struct {
	ID, Kind, Request string
	Version           int
	Body              json.RawMessage
	Remove            bool
}

func (m Mutation) validate() error {
	if !identifier.MatchString(m.ID) || !identifier.MatchString(m.Request) || m.Version < 0 {
		return invalid
	}
	if m.Kind != "ticket" && m.Kind != "favorite" && m.Kind != "report" {
		return invalid
	}
	if m.Remove {
		if m.Kind == "ticket" || m.Version == 0 {
			return invalid
		}
		return nil
	}
	if len(m.Body) > 256<<10 || len(m.Body) < 2 || m.Body[0] != '{' {
		return invalid
	}
	if m.Kind == "ticket" {
		var t Ticket
		if json.Unmarshal(m.Body, &t) != nil {
			return invalid
		}
		var required struct{ Note *string }
		if json.Unmarshal(m.Body, &required) != nil || required.Note == nil {
			return invalid
		}
		for _, l := range t.Lines {
			if l.Back == nil || l.Dan == nil || l.BackDan == nil || l.Mode != t.Lines[0].Mode {
				return invalid
			}
		}
		return t.validate(false)
	}
	var b struct {
		Game, Title string
		Lines       []Line
		Text        string
	}
	if json.Unmarshal(m.Body, &b) != nil || games[b.Game].Name == "" || b.Title == "" || len(b.Title) > 240 {
		return invalid
	}
	if m.Kind == "favorite" {
		if len(b.Lines) < 1 || len(b.Lines) > 100 {
			return invalid
		}
		for _, l := range b.Lines {
			if !l.valid(games[b.Game]) {
				return invalid
			}
		}
	} else {
		var report struct {
			Version  int
			Cfg      struct{ Game, Mode string }
			Observed []int
			Mean     []float64
			Bounds   [][]int
			Details  []struct {
				Issue, Input, Result string
				Front, Back, Version int
			}
			Samples []struct {
				Issue string
				Rev   int
			}
		}
		n := games[b.Game].Front + 1
		if json.Unmarshal([]byte(b.Text), &report) != nil || report.Version != 1 || report.Cfg.Game != b.Game || len(report.Details) == 0 || len(report.Samples) < len(report.Details) || len(report.Samples) > 500 || len(report.Observed) != n || len(report.Mean) != n || len(report.Bounds) != n {
			return invalid
		}
		for _, pair := range report.Bounds {
			if len(pair) != 2 {
				return invalid
			}
		}
		for _, r := range report.Details {
			if !issueOK(b.Game, r.Issue) {
				return invalid
			}
		}
		for _, r := range report.Samples {
			if !issueOK(b.Game, r.Issue) {
				return invalid
			}
		}
	}
	return nil
}
func (s *Server) save(batch []Mutation) error {
	if len(batch) == 0 || len(batch) > 500 {
		return invalid
	}
	tx, e := s.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	for _, m := range batch {
		if e = m.validate(); e != nil {
			return e
		}
		data, _ := json.Marshal(m)
		hash := sha256.Sum256(data)
		var prev []byte
		e = tx.QueryRow("SELECT hash FROM requests WHERE id=?", m.Request).Scan(&prev)
		if e == nil {
			if !slices.Equal(prev, hash[:]) {
				return stale
			}
			continue
		}
		if !errors.Is(e, sql.ErrNoRows) {
			return e
		}
		var ver int
		var kind string
		e = tx.QueryRow("SELECT version,kind FROM items WHERE id=?", m.ID).Scan(&ver, &kind)
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			return e
		}
		if ver != m.Version || ver > 0 && kind != m.Kind {
			return stale
		}
		now := time.Now().Unix()
		if m.Remove {
			_, e = tx.Exec("DELETE FROM items WHERE id=?", m.ID)
		} else {
			_, e = tx.Exec("INSERT OR REPLACE INTO items VALUES(?,?,?,?,?)", m.ID, m.Kind, ver+1, string(m.Body), now)
			if e == nil && m.Kind == "ticket" {
				_, e = tx.Exec("INSERT INTO edits VALUES(?,?,?,?)", m.ID, ver+1, string(m.Body), now)
			}
		}
		if e != nil {
			return e
		}
		if _, e = tx.Exec("INSERT INTO requests VALUES(?,?)", m.Request, hash[:]); e != nil {
			return e
		}
	}
	if _, e = tx.Exec("UPDATE changes SET private=private+1"); e != nil {
		return e
	}
	return tx.Commit()
}

func snapshot(tx *sql.Tx) ([]Item, error) {
	rows, e := tx.Query("SELECT id,kind,version,body,at FROM items ORDER BY at DESC,rowid DESC")
	if e != nil {
		return nil, e
	}
	list := []Item{}
	for rows.Next() {
		var v Item
		var b []byte
		if e = rows.Scan(&v.ID, &v.Kind, &v.Version, &b, &v.At); e != nil {
			return nil, e
		}
		v.Body = b
		list = append(list, v)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	rows.Close()
	for i, v := range list {
		if v.Kind == "ticket" {
			var t Ticket
			if e = json.Unmarshal(v.Body, &t); e != nil {
				return nil, e
			}
			if !t.Deleted {
				if list[i].Results, e = outcomes(tx, t); e != nil {
					return nil, e
				}
			}
		}
	}
	return list, nil
}
func (s *Server) backup(path string) error {
	abs, e := filepath.Abs(path)
	if e != nil {
		return e
	}
	if !strings.HasSuffix(abs, ".sqlite") {
		return errors.New("备份应为新的 .sqlite 文件")
	}
	if _, err := os.Stat(abs); !os.IsNotExist(err) {
		return errors.New("备份路径必须不存在")
	}
	_, e = s.db.Exec("VACUUM INTO ?", abs)
	if e == nil {
		e = os.Chmod(abs, 0600)
	}
	return e
}
