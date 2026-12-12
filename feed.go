package main

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

//go:embed data/archive.ndjson
var archive string

func (s *Server) seed() error {
	var count int
	if err := s.db.QueryRow("SELECT count(*) FROM draws").Scan(&count); err != nil || count > 0 {
		return err
	}
	var ds []Draw
	sc := bufio.NewScanner(strings.NewReader(archive))
	for sc.Scan() {
		var d Draw
		if err := json.Unmarshal(sc.Bytes(), &d); err != nil {
			return err
		}
		if d.Date <= today() {
			ds = append(ds, d)
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	_, err := s.importDraws(ds)
	return err
}

type scalar string

func (s *scalar) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
		*s = scalar(v)
	} else {
		*s = scalar(b)
	}
	return nil
}
func cents(amount scalar) int64 {
	v := strings.ReplaceAll(strings.TrimSpace(string(amount)), ",", "")
	n, f, _ := strings.Cut(v, ".")
	if len(f) > 2 || len(n) == 0 {
		return -1
	}
	x, err := strconv.ParseInt(n+(f + "00")[:2], 10, 64)
	if err != nil || x <= 0 || x > 100000000000 {
		return -1
	}
	return x
}
func numbers(raw string, n int) ([]int, error) {
	fields := strings.Fields(strings.ReplaceAll(raw, ",", " "))
	if len(fields) == 1 && len(fields[0]) == n && n > 1 {
		fields = strings.Split(fields[0], "")
	}
	if len(fields) != n {
		return nil, errors.New("开奖号码位数错误")
	}
	out := make([]int, n)
	for i, s := range fields {
		x, e := strconv.Atoi(s)
		if e != nil {
			return nil, errors.New("公告包含非数字号码")
		}
		out[i] = x
	}
	return out, nil
}

type welfare struct {
	Name, Code, Date, Red, Blue, DetailsLink, Content string
	Sales, PoolMoney, FyjMoney, Addmoney, Addmoney2   scalar
	Prizegrades                                       []struct {
		Type               int
		Typenum, Typemoney scalar
	}
}
type sport struct {
	LotteryGameNum                                                                  scalar
	LotteryGameName, LotteryDrawNum, LotteryDrawTime, LotteryDrawResult, DrawPdfUrl string
	TotalSaleAmount, PoolBalanceAfterdraw, LotteryPromotionFlag                     scalar
	PrizeLevelList                                                                  []struct {
		PrizeLevel              string
		StakeCount, StakeAmount scalar
	}
}

func officialLink(v, domain, base string) string {
	u, e := url.Parse(v)
	if e == nil && u.Scheme == "https" && u.Hostname() == domain && u.User == nil {
		return u.String()
	}
	return base
}

type feedPage struct {
	PageNo, PageSize, Total int
	Draws                   []Draw `json:"-"`
}

func decodeFeed(game string, body io.Reader) (*feedPage, error) {
	g := games[game]
	var meta feedPage
	var out []Draw
	if game == "ssq" || game == "fc3d" {
		var feed struct {
			feedPage
			Result []welfare
		}
		if e := json.NewDecoder(body).Decode(&feed); e != nil {
			return nil, errors.New("福彩公告格式异常")
		}
		meta = feed.feedPage
		for _, r := range feed.Result {
			if r.Name != g.Name && !(game == "fc3d" && r.Name == "3D") {
				return nil, errors.New("福彩彩种不匹配")
			}
			f, e := numbers(r.Red, g.Front)
			if e != nil {
				return nil, e
			}
			b, e := numbers(r.Blue, g.Back)
			if e != nil {
				return nil, e
			}
			link := r.DetailsLink
			if strings.HasPrefix(link, "/") {
				link = "https://www.cwl.gov.cn" + link
			}
			d := Draw{Game: game, Issue: r.Code, Date: strings.Split(r.Date, "(")[0], Front: f, Back: b, URL: officialLink(link, "www.cwl.gov.cn", "https://www.cwl.gov.cn/ygkj/kjgg/"+g.ID+"/"), Area: r.Content, Sales: string(r.Sales), Pool: string(r.PoolMoney), Promotion: cents(r.Addmoney) > 0 || cents(r.Addmoney2) > 0}
			if game == "ssq" {
				for _, p := range r.Prizegrades {
					if p.Type > 0 && p.Type <= 6 {
						d.Prizes = append(d.Prizes, Prize{levels[p.Type], string(p.Typenum), cents(p.Typemoney)})
					}
					if p.Type == 7 && cents(p.Typemoney) > 0 {
						d.Special = "yes"
						d.Prizes = append(d.Prizes, Prize{"福运奖", string(p.Typenum), cents(p.Typemoney)})
					}
				}
				if d.Special == "" && cents(r.FyjMoney) > 0 {
					d.Special = "yes"
					d.Prizes = append(d.Prizes, Prize{"福运奖", "", cents(r.FyjMoney)})
				}
			}
			out = append(out, d)
		}
	} else {
		var feed struct {
			Value struct {
				feedPage
				List []sport
			}
		}
		if e := json.NewDecoder(body).Decode(&feed); e != nil {
			return nil, errors.New("体彩公告格式异常")
		}
		meta = feed.Value.feedPage
		for _, r := range feed.Value.List {
			if string(r.LotteryGameNum) != g.ID || !strings.Contains(r.LotteryGameName, g.Name) {
				return nil, errors.New("体彩彩种不匹配")
			}
			ns, e := numbers(r.LotteryDrawResult, g.Front+g.Back)
			if e != nil {
				return nil, e
			}
			d := Draw{Game: game, Issue: r.LotteryDrawNum, Date: strings.Split(r.LotteryDrawTime, " ")[0], Front: ns[:g.Front], Back: ns[g.Front:], Sales: string(r.TotalSaleAmount), Pool: string(r.PoolBalanceAfterdraw), URL: officialLink(r.DrawPdfUrl, "pdf.sporttery.cn", "https://www.lottery.gov.cn/"), Promotion: r.LotteryPromotionFlag == "1"}
			for _, p := range r.PrizeLevelList {
				name := strings.NewReplacer("（", "(", "）", ")", " ", "", "组三", "组选3", "组六", "组选6").Replace(p.PrizeLevel)
				d.Prizes = append(d.Prizes, Prize{name, string(p.StakeCount), cents(p.StakeAmount)})
			}
			out = append(out, d)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("来源未返回该页开奖，已保留历史")
	}
	seen := map[string]bool{}
	for _, d := range out {
		if !d.valid() || seen[d.Issue] {
			return nil, errors.New("期号、日期或开奖号码未通过校验")
		}
		seen[d.Issue] = true
	}
	meta.Draws = out
	return &meta, nil
}

func fetch(ctx context.Context, game string, page int) (*feedPage, error) {
	g, ok := games[game]
	if !ok || page < 1 || page > 500 {
		return nil, errors.New("彩种或页码无效")
	}
	base := fmt.Sprintf("https://webapi.sporttery.cn/gateway/lottery/getHistoryPageListV1.qry?gameNo=%s&provinceId=0&pageSize=30&isVerify=1&pageNo=%d", g.ID, page)
	ref := "https://www.lottery.gov.cn/"
	if game == "ssq" || game == "fc3d" {
		base = fmt.Sprintf("https://www.cwl.gov.cn/cwl_admin/front/cwlkj/search/kjxx/findDrawNotice?name=%s&issueCount=&issueStart=&issueEnd=&dayStart=&dayEnd=&pageNo=%d&pageSize=30&week=&systemType=PC", g.ID, page)
		ref = "https://www.cwl.gov.cn/ygkj/kjgg/" + g.ID + "/"
	}
	req, e := http.NewRequestWithContext(ctx, "GET", base, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("Referer", ref)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Caiji/1.1 (personal lottery archive)")
	cli := http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, e := cli.Do(req)
	if e != nil {
		return nil, errors.New("无法连接开奖来源，请检查网络后重试")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("开奖来源返回 HTTP %d", resp.StatusCode)
	}
	p, e := decodeFeed(game, io.LimitReader(resp.Body, 4<<20))
	if e != nil {
		return nil, e
	}
	if p.PageNo != page || p.PageSize != 30 || p.Total < 1 || p.Total > 15000 || len(p.Draws) != min(p.PageSize, p.Total-(page-1)*p.PageSize) {
		return nil, errors.New("来源页码或条数不一致，已保留原有进度")
	}
	return p, nil
}

func (s *Server) beginSync(game string) bool {
	s.lock.Lock()
	defer s.lock.Unlock()
	if s.updating[game] {
		return false
	}
	s.updating[game] = true
	return true
}

func (s *Server) endSync(game string) {
	s.lock.Lock()
	delete(s.updating, game)
	s.lock.Unlock()
}

func (s *Server) refresh(ctx context.Context, game string, page int) (int, error) {
	if !s.beginSync(game) {
		return 0, errors.New("当前彩种同步中，请稍后刷新")
	}
	defer s.endSync(game)
	p, e := fetch(ctx, game, page)
	var count int
	if e == nil {
		count, e = s.importDraws(p.Draws)
	}
	msg := ""
	if e != nil {
		msg = e.Error()
	}
	if page == 1 {
		_, err := s.db.Exec("INSERT INTO sources(game,last,error) VALUES(?,?,?) ON CONFLICT(game) DO UPDATE SET last=CASE WHEN excluded.error='' THEN excluded.last ELSE sources.last END,error=excluded.error", game, when(e == nil, time.Now().Unix(), int64(0)), msg)
		if err != nil {
			return 0, err
		}
		s.db.Exec("UPDATE changes SET public=public+1")
	}
	return count, e
}
func when[T any](ok bool, a, b T) T {
	if ok {
		return a
	}
	return b
}
func (s *Server) schedule(ctx context.Context) {
	for {
		now := time.Now().In(cn)
		for _, game := range []string{"ssq", "dlt", "fc3d", "pl3", "pl5"} {
			if ctx.Err() != nil {
				return
			}
			var last int64
			s.db.QueryRow("SELECT last FROM sources WHERE game=?", game).Scan(&last)
			if time.Since(time.Unix(last, 0)) < 4*time.Minute {
				continue
			}
			_, e := s.refresh(ctx, game, 1)
			if e == nil {
				var total int
				s.db.QueryRow("SELECT count(*) FROM draws WHERE game=?", game).Scan(&total)
				// 首次补齐近期样本，历史请求间隔执行。
				if total <= 30 {
					for page := 2; page <= 4; page++ {
						select {
						case <-ctx.Done():
							return
						case <-time.After(time.Second):
						}
						n, err := s.refresh(ctx, game, page)
						if err != nil || n == 0 {
							break
						}
					}
				}
			}
		}
		wait := time.Hour
		if now.Hour() >= 20 && now.Hour() < 24 {
			wait = 6 * time.Minute
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}
