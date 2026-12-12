package main

import (
	"fmt"
	"strings"
)

// 同年不同奖级可能先后结束。起止期及依据见 docs/promotions.md。
type campaign struct {
	Start, End, Text     string
	first, second, fixed string
	minimum              int64
	extra                bool
}

var campaigns = []campaign{
	{"26050", "26066", "单张单期满 18 元，三至六等奖另派 50%，七等奖另派 100%。", "", "", "26066", 1800, false},
	{"25038", "25057", "单张单期满 18 元。一、二等奖至 25057 期，三至九等奖另派 50% 至 25055 期。", "25057", "25057", "25055", 1800, false},
	{"24030", "24062", "须追加且单张单期满 15 元。一、二等奖至 24049 期，三至九等奖另派 50% 至 24062 期。", "24049", "24049", "24062", 1500, true},
	{"23039", "23059", "须追加且单张单期满 15 元。一、二等奖至 23058 期，固定奖至 23059 期，另派 50% 或 100% 以票面为准。", "23058", "23058", "23059", 1500, true},
	{"22040", "22068", "须追加且单张单期满 15 元。一、二等奖至 22059 期，固定奖另派 50% 至 22068 期，22050、22053、22056、22059 期另派 100%。", "22059", "22059", "22068", 1500, true},
	{"21039", "21059", "须追加。一等奖至 21059 期，二等奖至 21058 期，固定奖另派 50% 至 21057 期。", "21059", "21058", "21057", 0, true},
	{"20030", "20057", "须追加。一等奖至 20057 期，幸运奖至 20054 期，幸运奖看单期票面。", "20057", "", "", 0, true},
}

func (c campaign) covers(issue, level string) bool {
	end := c.fixed
	if level == levels[1] {
		end = c.first
	}
	if level == levels[2] {
		end = c.second
	}
	return issue >= c.Start && issue <= end
}

func (c campaign) bonus(d *Draw, h Hit, t Ticket) int64 {
	if h.Level == levels[1] || h.Level == levels[2] {
		base := d.amount(h.Level+"基本派奖", false)
		if !t.Extra || base < 0 {
			return base
		}
		additional := d.amount(h.Level+"追加派奖", false)
		if additional < 0 {
			return -1
		}
		return base + additional
	}
	if h.Cents <= 0 {
		return -1
	}
	if c.Start == "23039" {
		// 这一年的固定奖按纸票宣传栏决定，接口中固定奖派奖字段可能为 0。
		if t.PrintedRate == -1 {
			return 0
		}
		if t.PrintedRate == 0 {
			return -1
		}
		return h.Cents * int64(t.PrintedRate) / 100
	}
	rate := int64(50)
	switch d.Issue {
	case "22050", "22053", "22056", "22059":
		rate = 100
	}
	if c.Start == "26050" && h.Level == levels[7] {
		rate = 100
	}
	amount := d.amount(h.Level+"派奖", false)
	if amount != h.Cents*rate/100 {
		return -1
	}
	return amount
}

func applyPromotion(o *Outcome, t Ticket) {
	d := o.Draw
	for _, c := range campaigns {
		if d.Issue < c.Start || d.Issue > c.End {
			continue
		}
		o.BonusNote = c.Text
		if c.extra && !t.Extra {
			o.BonusNote += " 本票未追加，不参与。"
			return
		}
		if c.Start == "20030" && d.Issue <= "20054" && len(t.Issues) == 1 {
			o.BonusNote += " 幸运奖须查看原票，未计入。"
			o.Partial = true
			if !o.Won {
				o.Reason = "幸运奖需对照票面宣传栏"
			}
		}
		n := 0
		for _, l := range t.Lines {
			n += l.count(games["dlt"])
		}
		cost := int64(n*t.Multiple) * when(t.Extra, int64(300), int64(200))
		o.BonusNote += fmt.Sprintf(" 按所录号码推算单期 %d 元。", cost/100)
		uncertain := t.Cost > 0 && t.Cost != cost*int64(len(t.Issues)) && c.minimum > 0
		if !uncertain && cost < c.minimum {
			o.BonusNote += " 单期未满门槛，不参与。"
			return
		}
		covered, fixed := false, false
		for _, l := range o.Lines {
			for i := range l.Hits {
				h := &l.Hits[i]
				if !c.covers(d.Issue, h.Level) {
					continue
				}
				covered = true
				if h.Level != levels[1] && h.Level != levels[2] {
					fixed = true
				}
				if uncertain {
					h.Bonus = -1
				} else {
					h.Bonus = c.bonus(d, *h, t)
				}
				if h.Bonus < 0 {
					o.Partial = true
					continue
				}
				o.Bonus += h.Bonus * int64(h.Count)
			}
		}
		if covered && uncertain {
			o.BonusNote += " 实付与推算不一致，须核实单张单期金额。"
		}
		if c.Start == "23039" && fixed && t.PrintedRate == 0 {
			o.BonusNote += " 未确认票面比例时，不计固定奖派奖。"
		}
		if c.Start == "23039" && fixed && t.PrintedRate == -1 {
			o.BonusNote += " 票面已确认不参与固定奖派奖。"
		}
		if !covered && o.Won {
			o.BonusNote += " 所中奖级当期不参与。"
		}
		o.Cents += o.Bonus
		return
	}
	if d.Promotion || hasBonus(d.Prizes) {
		o.BonusNote = "该期开奖含活动信息，适用条件需查阅原公告。"
		if o.Won {
			o.Partial = true
		}
	}
}
func hasBonus(prizes []Prize) bool {
	for _, p := range prizes {
		if strings.Contains(p.Level, "派奖") && p.Cents > 0 {
			return true
		}
	}
	return false
}
