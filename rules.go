package main

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Game struct {
	Name                              string
	Front, Back, Max, MaxBack, Digits int
	ID                                string
}

var games = map[string]Game{
	"ssq": {"双色球", 6, 1, 33, 16, 7, "ssq"}, "dlt": {"大乐透", 5, 2, 35, 12, 5, "85"},
	"fc3d": {"福彩3D", 3, 0, 9, 0, 7, "3d"}, "pl3": {"排列3", 3, 0, 9, 0, 5, "35"}, "pl5": {"排列5", 5, 0, 9, 0, 5, "350133"},
}
var cn = time.FixedZone("北京时间", 8*3600)

func today() string { return time.Now().In(cn).Format(time.DateOnly) }
func dateOK(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil && s >= "2000-01-01" && s <= today()
}
func issueOK(game, issue string) bool {
	g, ok := games[game]
	if !ok || len(issue) != g.Digits {
		return false
	}
	for _, r := range issue {
		if r < '0' || r > '9' {
			return false
		}
	}
	n, _ := strconv.Atoi(issue[len(issue)-3:])
	return n > 0 && n <= 366 && (g.Digits == 5 || strings.HasPrefix(issue, "20"))
}

type Prize struct {
	Level, Count string
	Cents        int64
}
type Draw struct {
	Game, Issue, Date, URL, Area, Pool, Sales string
	Front, Back                               []int
	Prizes                                    []Prize
	// 未知、启用、停用不能混为同一状态。
	Special   string
	Promotion bool
	Rev       int
	Pending   *Draw  `json:",omitempty"`
	Declined  string `json:",omitempty"`
}
type Line struct {
	Mode                      string
	Front, Back, Dan, BackDan []int
}
type Receipt struct {
	Date   string
	Amount int64
}
type Ticket struct {
	Game, Date, Note string
	Issues           []string
	Lines            []Line
	Multiple         int
	PrintedRate      int
	Extra, Deleted   bool
	Cost             int64
	Receipts         []Receipt
}
type Hit struct {
	Level string
	Count int
	Cents int64
	Bonus int64
}
type Verdict struct {
	Hits        []Hit
	Front, Back int
	Reason      string
	Count       int
}
type Outcome struct {
	Issue, Reason, Rule string
	Draw                *Draw
	Lines               []Verdict
	Won                 bool
	Cents               int64
	Partial             bool
	Bonus               int64
	BonusNote           string
}

func inRange(nums []int, low, high int, unique bool) bool {
	seen := [36]bool{}
	for _, n := range nums {
		if n < low || n > high || unique && seen[n] {
			return false
		}
		seen[n] = true
	}
	return true
}

func validZone(n, max int, main, dan []int) bool {
	if n == 0 {
		return len(main) == 0 && len(dan) == 0
	}
	if len(main) < n || len(dan) >= n || len(dan) > 0 && len(main) == n || !inRange(main, 1, max, true) || !inRange(dan, 1, max, true) {
		return false
	}
	for _, b := range dan {
		if !slices.Contains(main, b) {
			return false
		}
	}
	return true
}
func (l Line) valid(g Game) bool {
	if g.Back != 0 {
		return l.Mode == "single" && validZone(g.Front, g.Max, l.Front, l.Dan) && validZone(g.Back, g.MaxBack, l.Back, l.BackDan)
	}
	if len(l.Front) != g.Front || len(l.Back)+len(l.Dan)+len(l.BackDan) != 0 || !inRange(l.Front, 0, 9, false) {
		return false
	}
	if l.Mode == "single" {
		return true
	}
	if g.Front != 3 {
		return false
	}
	a := slices.Clone(l.Front)
	slices.Sort(a)
	n := len(slices.Compact(a))
	return l.Mode == "group3" && n == 2 || l.Mode == "group6" && n == 3
}
func choose(n, k int) int {
	if k < 0 || k > n {
		return 0
	}
	x := 1
	for i := 1; i <= k; i++ {
		x = x * (n - i + 1) / i
	}
	return x
}
func (l Line) count(g Game) int {
	if g.Back == 0 {
		return 1
	}
	return choose(len(l.Front)-len(l.Dan), g.Front-len(l.Dan)) * choose(len(l.Back)-len(l.BackDan), g.Back-len(l.BackDan))
}
func (t Ticket) validate(temp bool) error {
	if t.PrintedRate != 0 && (t.Game != "dlt" || !t.Extra || t.PrintedRate != 50 && t.PrintedRate != 100 && t.PrintedRate != -1) {
		return errors.New("请核对大乐透票面派奖比例")
	}
	g, ok := games[t.Game]
	if !ok || len(t.Issues) == 0 || len(t.Issues) > 100 || len(t.Lines) == 0 || len(t.Lines) > 100 || t.Multiple < 1 || t.Multiple > 9999 || t.Extra && t.Game != "dlt" {
		return errors.New("请检查彩种、期数、注数、倍数或追加选项")
	}
	for i, s := range t.Issues {
		if !issueOK(t.Game, s) || slices.Contains(t.Issues[:i], s) {
			return errors.New("请输入不重复的完整期号")
		}
	}
	count := 0
	for i, l := range t.Lines {
		if !l.valid(g) {
			return fmt.Errorf("第 %d 注的范围、位数、重复号码或胆码不符合玩法", i+1)
		}
		count += l.count(g)
	}
	if int64(count)*int64(t.Multiple) > 1000000 {
		return errors.New("请核对组合数和倍数，单期合计超过系统上限")
	}
	if temp {
		return nil
	}
	if !dateOK(t.Date) || t.Cost <= 0 || t.Cost > 10000000000 || len(t.Note) > 1200 || t.Receipts == nil || len(t.Receipts) > 100 {
		return errors.New("请核对购买日期、实付金额、备注或实收条数")
	}
	for _, r := range t.Receipts {
		if !dateOK(r.Date) || r.Date < t.Date || r.Amount <= 0 || r.Amount > 1000000000000 {
			return errors.New("请核对到账日期与实收金额")
		}
	}
	return nil
}
func (d Draw) valid() bool {
	g, ok := games[d.Game]
	if !ok || !issueOK(d.Game, d.Issue) || !dateOK(d.Date) || len(d.Front) != g.Front || len(d.Back) != g.Back || d.Issue[:g.Digits-3] != d.Date[7-g.Digits:4] {
		return false
	}
	return (Line{Mode: "single", Front: d.Front, Back: d.Back}).valid(g)
}

var levels = []string{"", "一等奖", "二等奖", "三等奖", "四等奖", "五等奖", "六等奖", "七等奖", "八等奖", "九等奖"}

func tier(game, issue, special string, f, b int) (string, string) {
	k := f*10 + b
	if game == "ssq" {
		switch k {
		case 61:
			return levels[1], ""
		case 60:
			return levels[2], ""
		case 51:
			return levels[3], ""
		case 50, 41:
			return levels[4], ""
		case 40, 31:
			return levels[5], ""
		case 30:
			if issue >= "2026014" {
				switch special {
				case "yes":
					return "福运奖", ""
				case "no":
				default:
					return "", "当期福运奖适用状态待复核"
				}
			}
		}
		if b == 1 {
			return levels[6], ""
		}
		return "", ""
	}
	var n int
	if issue >= "26014" {
		n = map[int]int{52: 1, 51: 2, 50: 3, 42: 3, 41: 4, 40: 5, 32: 5, 31: 6, 22: 6, 30: 7, 21: 7, 12: 7, 2: 7}[k]
	} else {
		n = map[int]int{52: 1, 51: 2, 50: 3, 42: 4, 41: 5, 32: 6, 40: 7, 31: 8, 22: 8, 30: 9, 21: 9, 12: 9, 2: 9}[k]
	}
	return levels[n], ""
}
func (d Draw) amount(level string, extra bool) int64 {
	base, add := int64(-1), int64(-1)
	for _, p := range d.Prizes {
		if p.Level == level {
			base = p.Cents
		}
		if p.Level == level+"(追加)" {
			add = p.Cents
		}
	}
	if base <= 0 {
		return -1
	}
	if extra && (level == levels[1] || level == levels[2]) {
		if add <= 0 {
			return -1
		}
		base += add
	}
	return base
}

// 每个区按命中个数计算组合数，避免展开大复式。all 已包含胆码。
func distribution(all, dan, draw []int, size int) (res [7]int, matched int) {
	fixed := 0
	for _, n := range all {
		if slices.Contains(draw, n) {
			matched++
			if slices.Contains(dan, n) {
				fixed++
			}
		}
	}
	for i := fixed; i <= size; i++ {
		res[i] = choose(matched-fixed, i-fixed) * choose(len(all)-len(dan)-matched+fixed, size-len(dan)-i+fixed)
	}
	return
}
func judge(l Line, d Draw, extra bool, multiple int) Verdict {
	v := Verdict{Count: l.count(games[d.Game])}
	record := func(name string, count int) {
		if name == "" || count == 0 {
			return
		}
		for i, h := range v.Hits {
			if h.Level == name {
				v.Hits[i].Count += count
				return
			}
		}
		v.Hits = append(v.Hits, Hit{Level: name, Count: count, Cents: d.amount(name, extra)})
	}
	if len(d.Back) == 0 {
		for i, n := range l.Front {
			if n == d.Front[i] {
				v.Front++
			}
		}
		if l.Mode == "single" && slices.Equal(l.Front, d.Front) {
			name := map[string]string{"fc3d": "单选", "pl3": "直选", "pl5": "一等奖"}[d.Game]
			record(name, multiple)
		} else if l.Mode != "single" {
			a, b := slices.Clone(l.Front), slices.Clone(d.Front)
			slices.Sort(a)
			slices.Sort(b)
			if slices.Equal(a, b) {
				record(map[string]string{"group3": "组选3", "group6": "组选6"}[l.Mode], multiple)
				v.Front = 3
			} else {
				v.Front = 0
			}
		}
		return v
	}
	fs, f := distribution(l.Front, l.Dan, d.Front, len(d.Front))
	bs, b := distribution(l.Back, l.BackDan, d.Back, len(d.Back))
	v.Front = f
	v.Back = b
	for x := 6; x >= 0; x-- {
		for y := 2; y >= 0; y-- {
			count := fs[x] * bs[y]
			if count == 0 {
				continue
			}
			name, why := tier(d.Game, d.Issue, d.Special, x, y)
			if why != "" {
				v.Reason = why
			}
			record(name, count*multiple)
		}
	}
	return v
}
func check(t Ticket, issue string, d *Draw) Outcome {
	o := Outcome{Issue: issue, Draw: d}
	if d == nil || !d.valid() || d.Issue != issue || d.Game != t.Game {
		o.Reason = "等待当期开奖公告或数据补齐"
		return o
	}
	if d.Pending != nil {
		o.Reason = "同一期的号码或日期出现冲突，已暂停核对。请在开奖大厅对照官方公告。"
		return o
	}
	if d.Date < "2020-01-01" {
		o.Reason = "早期规则尚未核准，请按原公告人工复核"
		return o
	}
	o.Rule = "位置型 · " + games[d.Game].Name
	if d.Game == "ssq" {
		o.Rule = "双色球 · 2026014 期前"
		if issue >= "2026014" {
			o.Rule = "双色球 · 2026014 期起"
		}
	}
	if d.Game == "dlt" {
		o.Rule = "大乐透 · 26014 期前"
		if issue >= "26014" {
			o.Rule = "大乐透 · 26014 期起"
		}
	}
	for _, l := range t.Lines {
		v := judge(l, *d, t.Extra, t.Multiple)
		if v.Reason != "" {
			o.Reason = v.Reason
		}
		for _, h := range v.Hits {
			o.Won = true
			if h.Cents < 0 {
				o.Partial = true
			} else {
				o.Cents += h.Cents * int64(h.Count)
			}
		}
		o.Lines = append(o.Lines, v)
	}
	if d.Game == "dlt" {
		applyPromotion(&o, t)
	} else if d.Promotion && o.Won {
		o.Partial = true
	}
	return o
}
