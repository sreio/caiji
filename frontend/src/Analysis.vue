<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { app, draws, game, navigate, problem, view } from './app';
import { games, stats, periods, holes, pad, gap } from './domain';
import { table } from './export';
import Chart from './Chart.vue';
import Balls from './Balls.vue';
const area = ref(0),
  size = ref(30),
  metric = ref('出现次数'),
  from = ref(''),
  to = ref(''),
  selected = ref<number | null>(null),
  sort = ref('号码顺序');
const sample = computed(() =>
  periods(
    draws.value.filter((d) => (!from.value || d.Date >= from.value) && (!to.value || d.Date <= to.value)),
    size.value
  )
);
const gaps = computed(() => holes(sample.value));
const rows = computed(() => stats(sample.value, app.game, area.value));
const sorted = computed(() =>
  [...rows.value].sort((a, b) =>
    sort.value === '频次降序'
      ? b.count - a.count
      : sort.value === '遗漏降序'
        ? b.missing - a.missing
        : a.num - b.num
  )
);
const label = (n: number) => (game.value.b ? pad(n) : String(n));
const sel = computed(() => rows.value.find((x) => x.num === selected.value));
const isTrend = computed(() => metric.value === '逐期走势');
const graph = computed(() => {
  if (!isTrend.value)
    return {
      values: rows.value.map((x) => (metric.value === '当前遗漏' ? x.missing : x.count)),
      labels: rows.value.map((x) => label(x.num))
    };
  const vs: (number | null)[] = [],
    ls: string[] = [];
  sample.value.forEach((d, i) => {
    if (i && gap(sample.value[i - 1], d)) {
      vs.push(null);
      ls.push('缺期');
    }
    vs.push((sel.value ?? rows.value[0]).marks[i]);
    ls.push(d.Issue);
  });
  return { values: vs.reverse(), labels: ls.reverse() };
});
const structure = computed(() =>
  sample.value.map((d, i) => {
    const a = d.Front,
      b = sample.value[i + 1],
      threshold = Math.floor(game.value.max / 2),
      nums = new Set(a);
    return {
      d,
      total: a.reduce((s, x) => s + x, 0),
      span: Math.max(...a) - Math.min(...a),
      odd: a.filter((x) => x % 2).length,
      big: a.filter((x) => x > threshold).length,
      repeat: b && !gap(d, b) ? Array.from(nums).filter((n) => b.Front.includes(n)).length : '—',
      adj: [...nums].filter((n) => nums.has(n + 1)).length
    };
  })
);
watch(
  () => app.game,
  () => {
    area.value = 0;
    from.value = to.value = '';
    selected.value = null;
  }
);
watch(size, (v) => {
  if (v) from.value = to.value = '';
});
watch(area, () => (selected.value = null));
function exportStats(excel: boolean) {
  if (!sample.value.length) {
    problem(Error('所选时段没有可导出的开奖'));
    return;
  }
  const focus = sel.value ?? rows.value[0];
  const data =
    metric.value === '结构'
      ? [
          ['期号', '和值', '跨度', '奇数', '大号', '重号', '连号对'],
          ...structure.value.map((r) => [r.d.Issue, r.total, r.span, r.odd, r.big, r.repeat, r.adj])
        ]
      : isTrend.value
        ? [
            ['期号', '开奖日期', '号码', '出现次数'],
            ...sample.value.map((d, i) => [d.Issue, d.Date, label(focus.num), focus.marks[i]]).reverse()
          ]
        : [
            ['号码', '出现期数', '总次数', '出现率', '当前遗漏', '平均遗漏'],
            ...sorted.value.map((r) => [
              label(r.num),
              r.count,
              r.total,
              ((r.count / sample.value.length) * 100).toFixed(1) + '%',
              (r.lower ? '≥' : '') + r.missing,
              r.avg
            ])
          ];
  table(
    game.value.name + '-' + metric.value,
    [
      [
        game.value.name,
        metric.value,
        '有效期数',
        sample.value.length,
        '起始期',
        sample.value.at(-1)?.Issue || '',
        '截止期',
        sample.value[0]?.Issue || ''
      ],
      ['间断', ...gaps.value],
      ...data
    ],
    excel
  ).catch(problem);
}
</script>
<template>
  <div class="filters row wrap">
    <select v-model="app.game" aria-label="分析彩种">
      <option v-for="(g, k) in games" :value="k">{{ g.name }}</option>
    </select>
    <select v-if="metric !== '结构'" v-model="area" aria-label="号码区域">
      <option :value="0">{{ game.b ? game.unit : '全部位置' }}</option>
      <option v-if="game.b" :value="1">{{ game.other }}</option>
      <template v-else
        ><option v-for="k in game.n" :value="k">第 {{ k }} 位</option></template
      >
    </select>
    <select aria-label="分析期数" v-model="size">
      <option v-for="r in [10, 30, 50, 100]" :value="r">近 {{ r }} 期</option>
      <option :value="0">全部 / 日期</option>
    </select>
    <small>有效 {{ sample.length }}{{ size ? '/' + size : '' }} 期</small>
    <button class="border right" @click="exportStats(false)">CSV</button
    ><button class="border" @click="exportStats(true)">Excel</button>
  </div>
  <div v-if="!size" class="row wrap filters">
    <input aria-label="分析起始" type="date" v-model="from" />至<input
      aria-label="分析截止"
      type="date"
      v-model="to"
    />
  </div>
  <div class="strip warn" v-if="gaps.length">资料不连续 · {{ gaps.join('、') }}，遗漏只统计可确认区间。</div>
  <section class="panel">
    <div class="between wrap">
      <h2>号码分布</h2>
      <div class="segments">
        <button
          v-for="k in ['出现次数', '当前遗漏', '逐期走势', '结构']"
          :class="{ selected: metric === k }"
          @click="metric = k"
        >
          {{ k }}
        </button>
      </div>
    </div>
    <p v-if="!sample.length" class="empty">所选时段暂无资料</p>
    <template v-else-if="metric !== '结构'">
      <div v-if="isTrend" class="row filters">
        <select v-model="selected">
          <option :value="null">首个号码</option>
          <option v-for="s in rows" :value="s.num">{{ label(s.num) }}</option></select
        ><small>每期出现次数，缺期断开</small>
      </div>
      <Chart
        :labels="graph.labels"
        :values="graph.values"
        :label="metric === '出现次数' ? '出现期数' : metric"
        :lines="isTrend"
        @pick="
          (i) => {
            if (!isTrend) selected = rows[i]?.num;
          }
        "
      />
      <div class="between wrap">
        <small>点击号码查看对应期次 · 历史结果不能预测下一期</small
        ><select v-model="sort" aria-label="排序">
          <option>号码顺序</option>
          <option>频次降序</option>
          <option>遗漏降序</option>
        </select>
      </div>
    </template>
    <template v-else>
      <p>{{ game.unit }}大于 {{ Math.floor(game.max / 2) }} 计为大号。重号按相邻两期共有的不同号码计数。</p>
      <div class="scroll">
        <table>
          <thead>
            <tr>
              <th>期号</th>
              <th>和值</th>
              <th>跨度</th>
              <th>奇数</th>
              <th>大号</th>
              <th>重号</th>
              <th>连号对</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="v in structure" :key="v.d.Issue">
              <td>
                <button class="link" @click="view(v.d)">{{ v.d.Issue }}</button>
              </td>
              <td>{{ v.total }}</td>
              <td>{{ v.span }}</td>
              <td>{{ v.odd }}</td>
              <td>{{ v.big }}</td>
              <td>{{ v.repeat }}</td>
              <td>{{ v.adj }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
  </section>
  <section v-if="sel && metric !== '结构'" class="panel stack">
    <div class="between">
      <h3>{{ label(sel.num) }} · 出现于 {{ sel.count }} 期</h3>
      <button class="link" @click="selected = null">收起</button>
    </div>
    <div class="drill">
      <button v-for="d in sample.filter((d, i) => sel?.marks[i])" class="bar wrap" @click="view(d)">
        {{ d.Issue }}<Balls :row="d" />
      </button>
    </div>
  </section>
  <section v-if="metric !== '结构' && sample.length" class="panel">
    <div class="between wrap">
      <h3>号码明细</h3>
      <button
        class="link"
        @click="
          app.trial = '';
          navigate('历史实验');
        "
      >
        打开历史实验 →
      </button>
    </div>
    <div class="scroll">
      <table>
        <thead>
          <tr>
            <th>号码</th>
            <th>期数 / 总次数</th>
            <th>出现率</th>
            <th>当前遗漏</th>
            <th>平均遗漏</th>
            <th>近 10 期</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="r in sorted" :key="r.num">
            <td>
              <button class="ball neutral" @click="selected = r.num">{{ label(r.num) }}</button>
            </td>
            <td>{{ r.count }} / {{ r.total }}</td>
            <td>{{ ((r.count / sample.length) * 100).toFixed(1) }}%</td>
            <td>{{ r.lower ? '≥' : '' }}{{ r.missing }}</td>
            <td>{{ r.avg }}</td>
            <td>
              <div class="heat">
                <i v-for="(m, i) in r.marks.slice(0, 10).reverse()" :key="i" :class="{ lit: m }"></i>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>
