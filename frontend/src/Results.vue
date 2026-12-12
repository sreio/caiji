<script setup lang="ts">
import { money, type Outcome, type Line } from './domain';
import { link } from './app';
import Balls from './Balls.vue';
defineProps<{ results: Outcome[]; lines: Line[] }>();
</script>
<template>
  <section v-for="o in results" :key="o.Issue" class="outcome stack">
    <div class="between">
      <h3>第 {{ o.Issue }} 期</h3>
      <span class="badge" :class="{ warn: o.Reason }">{{
        o.Reason ? '待核对' : o.Won ? '已命中' : '未中奖'
      }}</span>
    </div>
    <p v-if="o.Reason" class="strip warn">{{ o.Reason }}</p>
    <div v-if="o.Draw && !o.Draw.Pending">
      <small>开奖号码 · {{ o.Draw.Date }}</small
      ><Balls class="medium" :row="o.Draw" />
    </div>
    <div v-for="(l, i) in lines" :key="i" class="ticket-line">
      <small
        >第 {{ i + 1 }} 注 {{ l.Mode === 'group3' ? '组选 3' : l.Mode === 'group6' ? '组选 6' : '' }}
        {{ l.Dan?.length ? ' · 胆 ' + l.Dan.join(' ') : ''
        }}{{ l.BackDan?.length ? ' · 后胆 ' + l.BackDan.join(' ') : '' }}</small
      >
      <Balls class="medium" :mode="l.Mode" :row="l" :match="o.Draw?.Pending ? null : o.Draw" />
      <template v-if="o.Lines?.[i]">
        <div class="between wrap result-line">
          <b v-if="o.Draw?.Back?.length">命中 {{ o.Lines[i].Front }} + {{ o.Lines[i].Back }}</b>
          <b v-else>{{ l.Mode === 'single' ? '位置相同 ' + o.Lines[i].Front + ' 位' : '组选比对' }}</b>
          <span v-if="!o.Lines[i].Hits?.length">{{ o.Lines[i].Reason ? '待复核' : '未中奖' }}</span>
        </div>
        <template v-for="h in o.Lines[i].Hits" :key="h.Level">
          <div class="between">
            <span class="badge">{{ h.Level }} × {{ h.Count }}</span
            ><strong>{{ h.Cents < 0 ? '金额待确认' : money(h.Cents * h.Count) }}</strong>
          </div>
          <div v-if="h.Bonus" class="between">
            <span class="badge warn">活动派奖 × {{ h.Count }}</span>
            <strong>{{ h.Bonus < 0 ? '待复核' : '+ ' + money(h.Bonus * h.Count) }}</strong>
          </div>
        </template>
      </template>
    </div>
    <div v-if="o.Draw" class="stack">
      <small v-if="o.BonusNote" class="strip">派奖规则 · {{ o.BonusNote }}</small>
      <div v-if="o.Won" class="strip">
        <div v-if="o.Bonus > 0" class="between wrap">
          <span>常规奖金 {{ money(o.Cents - o.Bonus) }}</span
          ><span>活动派奖 {{ money(o.Bonus) }}</span>
        </div>
        <b
          >{{ o.Partial ? '已知奖金' : o.Bonus > 0 ? '含派奖合计' : '基础与追加合计' }}　{{
            o.Partial && !o.Cents ? '待确认' : money(o.Cents)
          }}</b
        >
        <p v-if="o.Partial">部分奖金或活动资格需要查阅公告。</p>
      </div>
      <div class="between">
        <small>{{ o.Rule }} · 公告 v{{ o.Draw.Rev }}</small
        ><button class="link" @click="link(o.Draw.URL)">查看公告 ↗</button>
      </div>
    </div>
  </section>
</template>
