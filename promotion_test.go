package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDLTBonusActualArchive(t *testing.T) {
	var d Draw
	for _, row := range strings.Split(archive, "\n") {
		if strings.Contains(row, "\"26051\"") {
			if e := json.Unmarshal([]byte(row), &d); e != nil {
				t.Fatal(e)
			}
			break
		}
	}
	if d.Game != "dlt" {
		t.Fatal("缺少第26051期样本")
	}
	line := Line{Mode: "single", Front: []int{1, 2, 3, 4, 5}, Back: []int{2, 11}}
	for _, c := range []struct {
		multiple, periods  int
		extra              bool
		cost, bonus, total int64
		pending            bool
	}{
		{8, 1, false, 1600, 0, 5600, false},
		{9, 1, false, 1800, 6300, 12600, false},
		{6, 1, true, 1800, 4200, 8400, false},
		{5, 2, true, 3000, 0, 3500, false},
		{6, 2, true, 3600, 4200, 8400, false},
		{6, 1, true, 1500, 0, 4200, true},
	} {
		ticket := Ticket{Game: "dlt", Issues: []string{"26051", "26052"}[:c.periods], Multiple: c.multiple, Extra: c.extra, Lines: []Line{line}, Cost: c.cost}
		out := check(ticket, d.Issue, &d)
		if !out.Won || out.Bonus != c.bonus || out.Cents != c.total || out.Partial != c.pending {
			t.Errorf("%+v 结果 %+v", c, out)
		}
	}
	// 同一张多注票合并判断门槛，派奖仅按命中的组合和倍数计算。
	combo := Line{Mode: "single", Front: []int{1, 2, 3, 4, 5, 6}, Back: []int{2, 11}}
	out := check(Ticket{Game: "dlt", Issues: []string{d.Issue}, Lines: []Line{combo, line, line, line}, Multiple: 1, Cost: 1800}, d.Issue, &d)
	if out.Bonus != 6300 || out.Cents != 12600 || out.Partial {
		t.Fatal(out)
	}
	line.Front = []int{13, 18, 28, 32, 33}
	out = check(Ticket{Game: "dlt", Issues: []string{d.Issue}, Lines: []Line{line}, Multiple: 9, Cost: 1800}, d.Issue, &d)
	if out.Partial || out.Bonus != 0 || !out.Won {
		t.Fatal("2026年一等奖不参与本次派奖")
	}
}

func TestDLTPromotionBoundaries(t *testing.T) {
	for _, r := range []struct {
		issue   string
		extra   bool
		rate    int
		bonus   int64
		partial bool
	}{
		{"26049", false, 0, 0, false}, {"26050", false, 0, 4500, false}, {"26066", false, 0, 4500, false}, {"26067", false, 0, 0, false},
		{"25055", false, 0, 2250, false}, {"25056", false, 0, 0, false}, {"24062", true, 0, 2250, false}, {"24063", true, 0, 0, false}, {"24048", false, 0, 0, false},
		{"23039", true, 0, 0, true}, {"23059", true, 50, 2250, false}, {"23057", true, 100, 4500, false}, {"23040", true, -1, 0, false},
		{"22050", true, 0, 4500, false}, {"22068", true, 0, 2250, false}, {"21057", true, 0, 2250, false}, {"21058", true, 0, 0, false},
	} {
		name := when(r.issue >= "26014", "七等奖", "九等奖")
		amount := when(r.issue >= "26014" || r.issue == "22050", int64(500), int64(250))
		d := Draw{Game: "dlt", Issue: r.issue, Date: "20" + r.issue[:2] + "-04-01", Front: []int{10, 11, 12, 13, 14}, Back: []int{1, 2}, Prizes: []Prize{{name, "", 500}, {name + "派奖", "", amount}}}
		if r.issue == "26049" || r.issue == "26067" || r.issue == "24063" {
			d.Prizes = d.Prizes[:1]
		}
		ticket := Ticket{Game: "dlt", Issues: []string{d.Issue}, Multiple: 9, Extra: r.extra, PrintedRate: r.rate, Lines: []Line{{Mode: "single", Front: []int{1, 2, 3, 4, 5}, Back: []int{1, 2}}}}
		o := check(ticket, d.Issue, &d)
		if o.Bonus != r.bonus || o.Partial != r.partial || o.Cents != 4500+r.bonus {
			t.Errorf("%+v 得到 %+v", r, o)
		}
	}
}

func TestUnknownCampaignIsNotCredited(t *testing.T) {
	d := Draw{Game: "dlt", Issue: "26067", Date: "2026-06-17", Front: []int{10, 11, 12, 13, 14}, Back: []int{1, 2}, Prizes: []Prize{{"七等奖", "", 500}, {"七等奖派奖", "", 500}}}
	result := check(Ticket{Game: "dlt", Issues: []string{d.Issue}, Multiple: 9, Lines: []Line{{Mode: "single", Front: []int{1, 2, 3, 4, 5}, Back: []int{1, 2}}}}, d.Issue, &d)
	if !result.Partial || result.Bonus != 0 || result.Cents != 4500 {
		t.Fatal(result)
	}
}

func TestLuckyPrizeRequiresPaperTicket(t *testing.T) {
	d := Draw{Game: "dlt", Issue: "20054", Date: "2020-06-24", Front: []int{6, 7, 8, 9, 10}, Back: []int{1, 2}}
	ticket := Ticket{Game: "dlt", Issues: []string{d.Issue}, Multiple: 1, Extra: true, Lines: []Line{{Mode: "single", Front: []int{1, 2, 3, 4, 5}, Back: []int{3, 4}}}}
	if o := check(ticket, d.Issue, &d); !o.Partial || o.Reason == "" || o.Won || o.Bonus != 0 {
		t.Fatal("幸运奖不能通过号码推算", o)
	}
	d.Issue = "20055"
	ticket.Issues[0] = d.Issue
	if o := check(ticket, d.Issue, &d); o.Partial || o.Reason != "" || o.Won {
		t.Fatal("幸运奖已结束", o)
	}
}

func TestFloatingAndUnknownBonuses(t *testing.T) {
	d := Draw{Game: "dlt", Issue: "25051", Date: "2025-05-10", Front: []int{2, 4, 13, 29, 31}, Back: []int{5, 12}, Prizes: []Prize{
		{"一等奖", "5", 1000000000}, {"一等奖(追加)", "2", 800000000}, {"一等奖基本派奖", "5", 151515100}, {"一等奖追加派奖", "2", 121212100},
	}}
	tkt := Ticket{Game: "dlt", Issues: []string{d.Issue}, Multiple: 6, Extra: true, Lines: []Line{{Mode: "single", Front: d.Front, Back: d.Back}}, Cost: 1800}
	o := check(tkt, d.Issue, &d)
	if o.Partial || o.Bonus != 272727200*6 || o.Cents != 2072727200*6 {
		t.Fatal(o)
	}
	d.Prizes = d.Prizes[:3]
	o = check(tkt, d.Issue, &d)
	if !o.Partial || o.Bonus != 0 || o.Cents != 1800000000*6 {
		t.Fatal("缺少对应的追加派奖金额，不能冒算")
	}
	tkt.Multiple = 9
	tkt.Extra = false
	o = check(tkt, d.Issue, &d)
	if o.Partial || o.Bonus != 151515100*9 {
		t.Fatal(o)
	}
}
