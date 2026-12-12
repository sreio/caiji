package main

import (
	"strings"
	"testing"
)

func TestRuleTransitions(t *testing.T) {
	for _, r := range []struct {
		game, issue, flag string
		front, back       int
		level             string
		pending           bool
	}{
		{"ssq", "2026013", "", 3, 0, "", false},
		{"ssq", "2026014", "", 3, 0, "", true},
		{"ssq", "2026014", "no", 3, 0, "", false},
		{"ssq", "2026031", "yes", 3, 0, "福运奖", false},
		{"ssq", "2026031", "", 0, 1, "六等奖", false},
		{"ssq", "2026031", "", 4, 0, "五等奖", false},
		{"ssq", "2026031", "", 5, 0, "四等奖", false},
		{"dlt", "26013", "", 4, 2, "四等奖", false},
		{"dlt", "26014", "", 4, 2, "三等奖", false},
		{"dlt", "26014", "", 0, 2, "七等奖", false},
		{"dlt", "26014", "", 3, 1, "六等奖", false},
		{"dlt", "26014", "", 1, 1, "", false},
	} {
		got, reason := tier(r.game, r.issue, r.flag, r.front, r.back)
		if got != r.level || (reason != "") != r.pending {
			t.Errorf("%+v 得到 %s %s", r, got, reason)
		}
	}
}

func TestPositionAndGroups(t *testing.T) {
	for _, r := range []struct {
		game, mode    string
		input, result []int
		level         string
	}{
		{"pl3", "single", []int{0, 1, 0}, []int{0, 0, 1}, ""},
		{"pl3", "group3", []int{0, 1, 0}, []int{0, 0, 1}, "组选3"},
		{"pl3", "group3", []int{0, 1, 1}, []int{0, 0, 1}, ""},
		{"fc3d", "group6", []int{0, 1, 2}, []int{2, 0, 1}, "组选6"},
		{"fc3d", "single", []int{0, 0, 0}, []int{0, 0, 0}, "单选"},
		{"pl5", "single", []int{0, 0, 1, 0, 2}, []int{0, 0, 1, 0, 2}, "一等奖"},
	} {
		l := Line{Mode: r.mode, Front: r.input}
		if !l.valid(games[r.game]) {
			t.Fatal("合法票被拒绝")
		}
		v := judge(l, Draw{Game: r.game, Front: r.result}, false, 3)
		if r.level == "" && len(v.Hits) > 0 || r.level != "" && (len(v.Hits) != 1 || v.Hits[0].Level != r.level || v.Hits[0].Cents != -1 || v.Hits[0].Count != 3) {
			t.Errorf("%+v 得到 %+v", r, v)
		}
	}
	for _, l := range []Line{{Mode: "single", Front: []int{1, 2, 3, 4}}, {Mode: "group3", Front: []int{1, 2, 3}}, {Mode: "group6", Front: []int{1, 1, 3}}, {Mode: "single", Front: []int{1, 1, 10}}} {
		if l.valid(games["pl3"]) {
			t.Fatal("非法号码被接受")
		}
	}
}

func TestCombinationAgainstExpansion(t *testing.T) {
	d := Draw{Game: "dlt", Issue: "26028", Date: "2026-03-18", Front: []int{1, 2, 3, 4, 5}, Back: []int{1, 2}, Prizes: []Prize{{"一等奖", "", 50000}, {"一等奖(追加)", "", 40000}}}
	for _, dan := range [][]int{nil, {1}, {6}, {2, 6}} {
		for _, backDan := range [][]int{nil, {1}, {3}} {
			l := Line{"single", []int{1, 2, 3, 4, 5, 6, 7}, []int{1, 2, 3}, dan, backDan}
			if !l.valid(games["dlt"]) {
				t.Fatal("合法胆拖被拒绝")
			}
			v := judge(l, d, true, 2)
			want := map[string]int{}
			valid := 0
			for a := 1; a <= 7; a++ {
				for b := a + 1; b <= 7; b++ {
					for c := 1; c <= 3; c++ {
						fixed := true
						for _, x := range dan {
							if x == a || x == b {
								fixed = false
							}
						}
						if !fixed || len(backDan) > 0 && c == backDan[0] {
							continue
						}
						valid++
						f, k := 5, 2
						if a <= 5 {
							f--
						}
						if b <= 5 {
							f--
						}
						if c <= 2 {
							k--
						}
						level, _ := tier("dlt", d.Issue, "", f, k)
						if level != "" {
							want[level] += 2
						}
					}
				}
			}
			if v.Count != valid || len(want) != len(v.Hits) {
				t.Fatalf("展开与合并不同 %v %v", v, want)
			}
			for _, h := range v.Hits {
				if h.Count != want[h.Level] || h.Level == "一等奖" && h.Cents != 90000 {
					t.Errorf("注数或追加错误 %+v", h)
				}
			}
		}
	}
	if d.amount("二等奖", true) != -1 {
		t.Fatal("缺失金额不能认定为零")
	}
}

func TestOfficialFeedValidation(t *testing.T) {
	sample := `{"result":[{"name":"双色球","code":"2026025","date":"2026-03-08(日)","red":"01,02,03,04,05,06","blue":"07","fyjMoney":"5","prizegrades":[{"type":1,"typemoney":"6,000,000.50"}]}]}`
	ds, err := decodeFeed("ssq", strings.NewReader(sample))
	if err != nil || ds.Draws[0].amount("一等奖", false) != 600000050 || ds.Draws[0].Special != "yes" {
		t.Fatalf("解析失败 %v", err)
	}
	for _, bad := range []string{"", "{}", "<html>", strings.Replace(sample, "01,02", "01,01", 1), strings.Replace(sample, "2026025", "2025025", 1), strings.Replace(sample, "双色球", "3D", 1)} {
		if _, e := decodeFeed("ssq", strings.NewReader(bad)); e == nil {
			t.Error("错误公告应被拒绝")
		}
	}
	sports := `{"value":{"list":[{"lotteryGameNum":35,"lotteryGameName":"排列3","lotteryDrawNum":"26002","lotteryDrawTime":"2026-01-02","lotteryDrawResult":"001","prizeLevelList":[{"prizeLevel":"组三","stakeAmount":346}]}]}}`
	s, e := decodeFeed("pl3", strings.NewReader(sports))
	if e != nil || s.Draws[0].Front[0] != 0 || s.Draws[0].amount("组选3", false) != 34600 {
		t.Fatal("排列3解析异常")
	}
	if _, e = decodeFeed("pl5", strings.NewReader(sports)); e == nil {
		t.Fatal("禁止串彩种")
	}
}
