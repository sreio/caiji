package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"time"
)

//go:embed all:frontend/dist
var dist embed.FS
var files, _ = fs.Sub(dist, "frontend/dist")

func (s *Server) handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("/api/", s.api)
	m.Handle("/", http.FileServer(http.FS(files)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; worker-src 'self' blob:; frame-ancestors 'none'; base-uri 'none'")
		m.ServeHTTP(w, r)
	})
}
func serve(ctx context.Context, s *Server, listener net.Listener, auto bool) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	s.local = listener.Addr().(*net.TCPAddr).IP.IsLoopback()
	if auto {
		go s.schedule(ctx)
	} else {
		if _, e := s.db.Exec("UPDATE backfill SET state='paused' WHERE state='running'"); e != nil {
			return e
		}
	}
	go s.backfillLoop(ctx)
	srv := http.Server{Handler: s.handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		<-ctx.Done()
		timeout, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		srv.Shutdown(timeout)
	}()
	fmt.Println("彩记服务", listener.Addr().String())
	if err := srv.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

const defaultAddr = "127.0.0.1:17939"

func main() {
	base, e := os.UserConfigDir()
	if e != nil {
		log.Fatal(e)
	}
	dir := flag.String("data", filepath.Join(base, "Caiji"), "数据目录")
	addr := flag.String("addr", defaultAddr, "网页服务地址")
	offline := flag.Bool("no-sync", false, "关闭定时拉取")
	backup := flag.String("backup", "", "备份到一个新 .sqlite 文件并退出")
	once := flag.Bool("sync-once", false, "同步五彩种并退出")
	pages := flag.Int("pages", 1, "一次同步的页数，每页 30 期")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if *backup != "" || *once {
		s, e := openStore(*dir)
		if e != nil {
			log.Fatal(e)
		}
		defer s.db.Close()
		if *backup != "" {
			if e = s.backup(*backup); e != nil {
				log.Fatal(e)
			}
			return
		}
		if *pages < 1 || *pages > 500 {
			log.Fatal("同步页数需为 1 至 500")
		}
		failed := false
		for _, game := range []string{"ssq", "dlt", "fc3d", "pl3", "pl5"} {
			for page := 1; page <= *pages; page++ {
				if page > 1 {
					time.Sleep(time.Second)
				}
				n, err := s.refresh(ctx, game, page)
				fmt.Println(games[game].Name, page, n, err)
				if err != nil {
					failed = true
					break
				}
			}
		}
		if failed {
			log.Fatal("存在未同步的数据源")
		}
		return
	}
	if e = launch(ctx, *addr, *dir, !*offline); e != nil {
		log.Fatal(e)
	}
}
