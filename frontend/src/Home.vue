<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { ArrowRight, Refresh, ArrowLeft, Search, Tickets } from '@element-plus/icons-vue';
import {
  app,
  game,
  draws,
  history,
  tickets,
  wallet,
  latest,
  temporary,
  view,
  sync,
  requireAccount,
  problem,
  api,
  promotion,
  navigate,
  refresh,
  link,
  message
} from './app';
import { games, lineText, stamp, status, holes, type Draw } from './domain';
import { table } from './export';
import Balls from './Balls.vue';
const recent = computed(() => draws.value[0]),
  onlyBonus = ref(false),
  rulesOpen = ref(false),
  n = ref(30),
  query = ref(''),
  start = ref(''),
  end = ref(''),
  page = ref(0),
  advanced = ref(false);
const range = computed(() =>
  draws.value
    .filter(
      (d) =>
        (!onlyBonus.value || promotion(d)) &&
        d.Issue.includes(query.value.trim()) &&
        (!start.value || d.Date >= start.value) &&
        (!end.value || d.Date <= end.value)
    )
    .slice(0, onlyBonus.value || query.value || start.value || end.value || !n.value ? undefined : n.value)
);
const rows = computed(() => range.value.slice(page.value * 10, (page.value + 1) * 10));
const missing = computed(() => holes(range.value));
const conflicts = computed(() => history.value?.list.filter((d) => d.Pending) ?? []);
async function resolve(d: Draw, accept: boolean) {
  if (
    !requireAccount() ||
    !confirm('请先核对官方当期公告。确定' + (accept ? '采用新公告' : '保留原公告') + '并重新计算关联票据吗？')
  )
    return;
  try {
    await api('resolve', { Game: d.Game, Issue: d.Issue, Rev: d.Rev, Accept: accept });
    await refresh(true);
    message('已确认公告，实收记录保持不变');
  } catch (e) {
    problem(e);
  }
}
const mine = computed(() => tickets.value.filter((e) => !e.Body.Deleted));
function count(filter: string) {
  return mine.value.filter((e) => {
    const s = status(e, latest(e.Body.Game));
    return filter === s || (filter === '待核对' && s === '待复核');
  }).length;
}
function related(d: Draw) {
  return mine.value.filter((e) => e.Body.Game === d.Game && e.Body.Issues.includes(d.Issue));
}
watch([query, n, start, end, onlyBonus], () => (page.value = 0));
watch(
  () => app.game,
  () => {
    onlyBonus.value = false;
    rulesOpen.value = false;
    query.value = start.value = end.value = '';
    page.value = 0;
  }
);
function download(excel: boolean) {
  table(
    game.value.name + '-开奖记录',
    [
      ['彩种', '期号', '开奖日期', '开奖号码', '销售额', '奖池', '来源', '获取时间', '派奖规则'],
      ...range.value.map((d) => [
        game.value.name,
        d.Issue,
        d.Date,
        lineText({ ...d, Dan: [], BackDan: [], Mode: 'single' }),
        d.Sales,
        d.Pool,
        d.URL,
        stamp(history.value?.last ?? 0),
        promotion(d)
      ])
    ],
    excel
  ).catch(problem);
}
</script>
<template>
  <div class="tabs">
    <button v-for="(g, k) in games" :key="k" :class="{ selected: app.game === k }" @click="app.game = k">
      {{ g.name }}
    </button>
  </div>
  <section class="panel stack" v-for="d in conflicts" :key="d.Issue">
    <h3>{{ d.Issue }} 期数据冲突 · 暂停核对与分析</h3>
    <div class="between wrap">
      <span>原记录 · {{ d.Date }}</span
      ><Balls :row="d" /><button class="link" @click="link(d.URL)">原来源 ↗</button>
    </div>
    <div class="between wrap">
      <span>新记录 · {{ d.Pending!.Date }}</span
      ><Balls :row="d.Pending!" /><button class="link" @click="link(d.Pending!.URL)">新来源 ↗</button>
    </div>
    <div class="row wrap">
      <button class="border" @click="resolve(d, false)">保留原公告</button
      ><button class="border" @click="resolve(d, true)">确认新公告</button>
    </div>
  </section>
  <div class="homegrid">
    <section class="panel hero">
      <div class="between">
        <h2>
          {{ game.name }} <span v-if="recent">第 {{ recent.Issue }} 期</span>
        </h2>
        <button aria-label="同步开奖" class="icon" :disabled="app.syncing" @click="sync(app.game)">
          <Refresh :class="{ spin: app.syncing }" />
        </button>
      </div>
      <template v-if="recent">
        <small
          >开奖日期 {{ recent.Date }}　·　{{
            history?.last ? '上次同步 ' + stamp(history.last) : '随附历史档案'
          }}</small
        >
        <Balls :row="recent" class="hero-balls" />
        <small v-if="promotion(recent)">派奖期 · {{ promotion(recent) }}</small>
        <div class="row actions">
          <button class="link" @click="view(recent)">查看详情 <ArrowRight /></button><span></span
          ><button class="link" @click="temporary(recent.Issue)">核对号码</button>
        </div>
      </template>
      <div class="empty" v-else>
        尚无已确认数据 <button class="link" @click="sync(app.game)">同步开奖</button>
      </div>
    </section>
    <section class="panel mint wallet-card">
      <h2><Tickets />我的票夹</h2>
      <template v-if="app.account">
        <button v-for="t in ['待开奖', '待核对']" :key="t" class="between bar" @click="wallet(t)">
          {{ t }}<b>{{ count(t) }} 张</b>
        </button>
        <button class="link" @click="wallet()">进入票夹 →</button>
      </template>
      <template v-else
        ><p>一张票记一次。多台设备随时查看，开奖后自动核对。</p>
        <button class="link" @click="requireAccount()">
          {{ app.ready ? '登录查看' : '设置私人密码' }} →
        </button></template
      >
    </section>
  </div>
  <p class="strip warn" v-if="history?.error">{{ history.error }} · 显示上次成功获取的资料，请核对期号。</p>
  <section class="panel list">
    <div class="between wrap">
      <h2>往期开奖</h2>
      <div class="row wrap">
        <button class="icon" aria-label="筛选和导出" @click="advanced = !advanced"><Search /></button>
        <select aria-label="历史期数" v-model="n" :disabled="onlyBonus" @change="query = start = end = ''">
          <option v-for="r in [10, 30, 50, 100]" :value="r">最近 {{ r }} 期</option>
          <option :value="0">全部 {{ draws.length }} 期</option>
        </select>
      </div>
    </div>
    <div class="between wrap">
      <label v-if="app.game === 'dlt'" class="check"
        ><input type="checkbox" v-model="onlyBonus" @change="n = 0" />只看派奖期</label
      >
      <button
        v-if="app.game === 'dlt' && history?.campaigns?.length"
        class="link"
        @click="rulesOpen = !rulesOpen"
        :aria-expanded="rulesOpen"
      >
        {{ rulesOpen ? '收起派奖规则' : '历年派奖规则' }}
      </button>
      <button class="link right" @click="navigate('设置')">
        {{ app.backfill.some((p) => p.State === 'running') ? '查看补档进度 →' : '历史补档 →' }}
      </button>
    </div>
    <section v-if="rulesOpen && app.game === 'dlt'" class="strip stack">
      <div v-for="c in history?.campaigns" :key="c.Start">
        <b>20{{ c.Start.slice(0, 2) }} 年 · {{ c.Start }} – {{ c.End }} 期</b>
        <p>{{ c.Text }}</p>
      </div>
      <small>仅列出已核实的全国活动。往期开奖随补档陆续显示，实际派奖请对照原票和当期公告。</small>
    </section>
    <div v-if="advanced" class="row wrap filters">
      <input v-model="query" placeholder="搜索完整或部分期号" aria-label="搜索期号" /><input
        type="date"
        v-model="start"
        aria-label="开始日期"
      /><input type="date" v-model="end" aria-label="结束日期" /><button
        class="link"
        @click="query = start = end = ''"
      >
        重置</button
      ><button class="border" @click="download(false)">CSV</button
      ><button class="border" @click="download(true)">Excel</button>
    </div>
    <div class="hist heads">
      <span>期号 / 日期</span><span>开奖号码</span><span>我的记录</span><span>详情</span>
    </div>
    <div class="hist record" v-for="d in rows" :key="d.Issue">
      <button class="column" @click="view(d)">
        <b>{{ d.Issue }}</b
        ><small>{{ d.Date }}</small>
        <span v-if="promotion(d)" class="badge warn">派奖</span>
      </button>
      <button @click="view(d)"><Balls :row="d" /></button
      ><button v-if="related(d).length" class="link" @click="wallet('全部记录', related(d)[0].ID)">
        {{ related(d).length }} 张票</button
      ><span v-else class="muted">—</span>
      <button aria-label="开奖详情" @click="view(d)"><ArrowRight /></button>
    </div>
    <div class="empty" v-if="!rows.length">此范围未找到开奖，可在设置里补齐往期。</div>
    <div class="between pager">
      <small
        >共 {{ range.length }} 期
        {{ missing.length && !query && !onlyBonus ? ' · ' + missing.length + ' 处不连续' : '' }}</small
      >
      <div class="row">
        <button class="icon" aria-label="前页" :disabled="!page" @click="page--"><ArrowLeft /></button
        >{{ page + 1 }} / {{ Math.max(1, Math.ceil(range.length / 10))
        }}<button class="icon" aria-label="后页" :disabled="page * 10 + 10 >= range.length" @click="page++">
          <ArrowRight />
        </button>
      </div>
    </div>
  </section>
</template>
