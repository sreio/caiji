package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"time"
)

const historyDelay = 5 * time.Second

type progress struct {
	Game, State, Error             string
	Page, Pages, Changed, Attempts int
	Due                            int64
}

func (s *Server) backfillStatus() ([]progress, error) {
	rows, err := s.db.Query("SELECT game,state,page,pages,changed,attempts,due,error FROM backfill ORDER BY rowid")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	a := []progress{}
	for rows.Next() {
		var p progress
		if err = rows.Scan(&p.Game, &p.State, &p.Page, &p.Pages, &p.Changed, &p.Attempts, &p.Due, &p.Error); err != nil {
			return nil, err
		}
		a = append(a, p)
	}
	return a, rows.Err()
}

func (s *Server) controlBackfill(action string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	switch action {
	case "start", "rescan":
		// 重复点击不重置已完成的页。仅在全部结束后允许重新核查。
		if action == "rescan" {
			if _, err = tx.Exec("DELETE FROM backfill WHERE NOT EXISTS (SELECT 1 FROM backfill WHERE state<>'done')"); err != nil {
				return err
			}
		}
		for _, g := range []string{"ssq", "dlt", "fc3d", "pl3", "pl5"} {
			if _, err = tx.Exec("INSERT OR IGNORE INTO backfill(game,state) VALUES(?,'running')", g); err != nil {
				return err
			}
		}
	case "pause":
		_, err = tx.Exec("UPDATE backfill SET state='paused' WHERE state='running'")
	case "resume":
		_, err = tx.Exec("UPDATE backfill SET state='running',attempts=0,due=0,error='' WHERE state IN ('paused','failed')")
	default:
		return invalid
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// 单一服务进程串行翻页，每次请求结束后再等待。即使浏览器退出也不依赖浏览器的连接。
func (s *Server) backfillLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(historyDelay):
		}
		if err := s.backfillStep(ctx, time.Now().Unix(), fetch); err != nil && ctx.Err() == nil {
			log.Print("历史补档进度未能保存，将重试")
		}
	}
}

func (s *Server) backfillStep(ctx context.Context, now int64, load func(context.Context, string, int) (*feedPage, error)) error {
	var game, oldest string
	var page, tries int
	err := s.db.QueryRow("SELECT game,page,oldest,attempts FROM backfill WHERE state='running' AND due<=? ORDER BY due,rowid LIMIT 1", now).Scan(&game, &page, &oldest, &tries)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if !s.beginSync(game) {
		return nil
	}
	defer s.endSync(game)
	p, fetchErr := load(ctx, game, page+1)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// 暂停或进度改变时丢弃在途页，继续时从同一页重试。
	var active bool
	if err = tx.QueryRow("SELECT EXISTS (SELECT 1 FROM backfill WHERE game=? AND page=? AND state='running')", game, page).Scan(&active); err != nil || !active {
		return err
	}
	next := ""
	if fetchErr == nil {
		for _, d := range p.Draws {
			if next == "" || d.Issue < next {
				next = d.Issue
			}
		}
		if next == "" || oldest != "" && next >= oldest {
			fetchErr = errors.New("来源返回重复页，未跳过该页")
		}
	}
	if fetchErr != nil {
		delays := []int64{60, 300, 900, 0}
		state := when(tries >= len(delays)-1, "failed", "running")
		_, err = tx.Exec("UPDATE backfill SET state=?,error=?,attempts=attempts+1,due=? WHERE game=?", state, fetchErr.Error(), now+delays[min(tries, len(delays)-1)], game)
	} else {
		n, e := writeDrawsTx(tx, p.Draws, nil)
		if e != nil {
			return e
		}
		pages := (p.Total + p.PageSize - 1) / p.PageSize
		state := when(page+1 == pages, "done", "running")
		_, err = tx.Exec("UPDATE backfill SET state=?,page=page+1,pages=?,oldest=?,changed=changed+?,attempts=0,due=?,error='' WHERE game=?", state, pages, next, n, now, game)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}
