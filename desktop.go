//go:build desktop

package main

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

type Desktop struct {
	ctx              context.Context
	mu               sync.RWMutex
	config, endpoint string
	client           *http.Client
	localURL         string
	startLocal       func() error
}

func (d *Desktop) Address() string { d.mu.RLock(); defer d.mu.RUnlock(); return d.endpoint }
func (d *Desktop) Connect(address string) error {
	address = strings.TrimRight(strings.TrimSpace(address), "/")
	u, e := url.Parse(address)
	if e != nil || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || !(u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback())) {
		return errors.New("请输入 HTTPS 服务地址，或本机 HTTP 地址")
	}
	jar, _ := cookiejar.New(nil)
	d.mu.Lock()
	defer d.mu.Unlock()
	if address == d.localURL {
		if err := d.startLocal(); err != nil {
			return err
		}
	}
	if e = os.WriteFile(d.config, []byte(address), 0600); e != nil {
		return e
	}
	d.endpoint = address
	d.client = &http.Client{Jar: jar, Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return nil
}

var endpointName = regexp.MustCompile("^[a-z]+$")

func (d *Desktop) Call(name, body string) (string, error) {
	if !endpointName.MatchString(name) {
		return "", invalid
	}
	d.mu.RLock()
	base, client := d.endpoint, d.client
	d.mu.RUnlock()
	req, e := http.NewRequestWithContext(d.ctx, "POST", base+"/api/"+name, strings.NewReader(body))
	if e != nil {
		return "", e
	}
	req.Header.Set("X-Caiji", "1")
	req.Header.Set("Content-Type", "application/json")
	resp, e := client.Do(req)
	if e != nil {
		return "", errors.New("同步服务不可达，请检查服务地址")
	}
	defer resp.Body.Close()
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
		return "", errors.New("该地址未返回彩记数据")
	}
	data, e := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	return string(data), e
}
func (d *Desktop) Save(name, encoded string) error {
	p, e := wr.SaveFileDialog(d.ctx, wr.SaveDialogOptions{Title: "保存导出文件", DefaultFilename: filepath.Base(name)})
	if e != nil {
		return e
	}
	if p == "" {
		return errors.New("已取消保存")
	}
	data, e := base64.StdEncoding.DecodeString(encoded)
	if e != nil {
		return e
	}
	return os.WriteFile(p, data, 0600)
}

var onDesktopReady func(context.Context)

func launch(ctx context.Context, addr, dir string, auto bool) error {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	d := &Desktop{config: filepath.Join(dir, "service.local"), localURL: "http://" + addr}
	d.startLocal = func() error {
		l, err := net.Listen("tcp", addr)
		if err != nil {
			// 已经启动的独立服务与桌面端共用同一地址。登录前先由前端核对协议。
			return nil
		}
		s, err := openStore(dir)
		if err != nil {
			l.Close()
			return err
		}
		if err = s.seed(); err != nil {
			l.Close()
			s.db.Close()
			return err
		}
		go func() {
			defer l.Close()
			defer s.db.Close()
			_ = serve(ctx, s, l, auto)
		}()
		return nil
	}
	saved, _ := os.ReadFile(d.config)
	if len(saved) == 0 || d.Connect(string(saved)) != nil {
		if err := d.Connect("http://" + addr); err != nil {
			return err
		}
	}
	return wails.Run(&options.App{Title: "彩记", Width: 1360, Height: 900, MinWidth: 760, MinHeight: 600, AssetServer: &assetserver.Options{Assets: files}, Bind: []interface{}{d}, OnStartup: func(c context.Context) { d.ctx = c }, OnDomReady: onDesktopReady})
}
