<script setup lang="ts">
import { ref, computed, onUnmounted, watch } from 'vue';
import { app, game, saved, draws, remember, update, problem, api, view } from './app';
import { games, periods, issueList, money, parseLine } from './domain';
import { experiment } from './experiment';
import { download, table } from './export';
import Chart from './Chart.vue';
type Report = ReturnType<typeof experiment>;
const mode = ref(app.trial ? '固定号码' : '随机模拟'),
  raw = ref(app.trial),
  size = ref(100),
  repeat = ref(1000),
  seed = ref(4821),
  until = ref(''),
  busy = ref(false),
  error = ref(''),
  report = ref<Report>(),
  filter = ref(-1);
const reports = computed(() => saved.value.filter((e) => e.Kind === 'report' && e.Body.Game === app.game));
const archived = computed(() =>
  report.value?.samples.some((s) => draws.value.find((d) => s.Issue === d.Issue)?.Rev !== s.Rev)
);
const sample = computed(() =>
  periods(
    draws.value.filter((d) => !until.value || d.Issue <= until.value),
    size.value
  )
);
const level = ref('');
const counts = computed(() => {
  const a = new Map<string, number>();
  for (const d of report.value?.details || []) if (d.Level) a.set(d.Level, (a.get(d.Level) || 0) + 1);
  return [...a.entries()];
});
const details = computed(() =>
  report.value?.details.filter(
    (r) => (filter.value < 0 || r.front === filter.value) && (!level.value || r.Level === level.value)
  )
);
function openDraw(issue: string, rev: number) {
  const d = draws.value.find((d) => d.Issue === issue && d.Rev === rev);
  if (d) view(d);
  else problem(Error('当前版本与实验快照不同，请在大厅查看最新公告'));
}
let serial = 0;
let task: Worker | undefined;
function cancel() {
  serial++;
  task?.terminate();
  task = undefined;
  busy.value = false;
}
onUnmounted(cancel);
watch(
  () => app.game,
  () => {
    cancel();
    raw.value = '';
    until.value = '';
    mode.value = '随机模拟';
    report.value = undefined;
    error.value = '';
  }
);
function run() {
  cancel();
  error.value = '';
  filter.value = -1;
  level.value = '';
  busy.value = true;
  const runID = serial;
  async function complete(r: Report) {
    try {
      const data = await api<{ Level: string; Amount: number; Rule: string }[]>('study', {
        Game: r.cfg.game,
        Rows: r.details.map((x) => ({ Issue: x.issue, Rev: x.version, Line: parseLine(x.input, r.cfg.game) }))
      });
      if (runID !== serial) return;
      r.details.forEach((x, i) => Object.assign(x, data[i]));
      report.value = r;
    } catch (e) {
      if (runID === serial) error.value = (e as Error).message;
    } finally {
      if (runID === serial) cancel();
    }
  }
  const cfg = { game: app.game, mode: mode.value, raw: raw.value, seed: seed.value, repeat: repeat.value };
  const ds = sample.value;
  const fallback = () => {
    try {
      void complete(experiment(cfg, ds));
    } catch (e) {
      error.value = (e as Error).message;
      cancel();
    }
  };
  try {
    if (
      until.value &&
      (issueList(until.value, app.game).length !== 1 || !draws.value.some((d) => d.Issue === until.value))
    )
      throw Error('截止期必须是已载入的一个完整期号');
  } catch (e) {
    error.value = (e as Error).message;
    cancel();
    return;
  }
  try {
    task = new Worker(new URL('./research.worker.ts', import.meta.url), { type: 'module' });
    task.onmessage = (e) => {
      if (e.data.error) {
        error.value = e.data.error;
        cancel();
      } else void complete(e.data.report);
    };
    task.onerror = (e) => {
      e.preventDefault();
      fallback();
    };
    task.postMessage(JSON.parse(JSON.stringify({ cfg, ds })));
  } catch {
    fallback();
  }
}
function show(text: string) {
  try {
    const r: Report = JSON.parse(text);
    if (
      !Array.isArray(r.details) ||
      !r.samples?.length ||
      !r.observed?.length ||
      !r.bounds ||
      r.cfg?.game !== app.game
    )
      throw Error();
    cancel();
    report.value = r;
    filter.value = -1;
    level.value = '';
    error.value = '';
  } catch {
    error.value = '无法读取这份历史报告';
  }
}
function save() {
  const r = report.value!;
  remember('report', {
    Game: r.cfg.game,
    Title: r.cfg.mode + ' · ' + r.details[0].issue + ' · ' + r.details.length + ' 期',
    Text: JSON.stringify(r)
  }).catch(problem);
}
function csv() {
  table(
    '逐期对照',
    [
      ['期号', '输入组', '开奖', '前区或位置', '后区', '版本', '奖级', '基础金额（元）', '规则'],
      ...report.value!.details.map((r) => [
        r.issue,
        r.input,
        r.result,
        r.front,
        r.back,
        r.version,
        r.Level || '未核算',
        r.Amount == null || r.Amount < 0 ? '待确认' : r.Amount / 100,
        r.Rule || ''
      ])
    ],
    false
  ).catch(problem);
}
</script>
<template>
  <section class="panel stack">
    <div class="fields">
      <label
        >彩种<select v-model="app.game">
          <option v-for="(g, k) in games" :value="k">{{ g.name }}</option>
        </select></label
      >
      <label
        >实验方法<select v-model="mode">
          <option>固定号码</option>
          <option>随机模拟</option>
          <option v-if="game.b">前 10 期频次</option>
        </select></label
      >
      <label
        >样本<select v-model="size">
          <option v-for="n in [30, 50, 100, 200, 500]" :value="n">近 {{ n }} 期</option>
        </select></label
      >
      <label>截止期号<input v-model="until" placeholder="最新一期" /></label>
    </div>
    <label v-if="mode === '固定号码'"
      >单式号码<input v-model="raw" placeholder="输入一组号码，分区请用 + 分隔"
    /></label>
    <div class="fields">
      <label>随机种子<input type="number" v-model.number="seed" /></label>
      <label>对照组数<input type="number" min="1" max="1000" v-model.number="repeat" /></label>
      <button class="primary" @click="busy ? cancel() : run()">{{ busy ? '取消计算' : '运行实验' }}</button>
    </div>
    <small
      >样本 {{ sample.length }} / {{ size }} 期 · 每期一注 ·
      {{
        mode === '前 10 期频次'
          ? '按此前十期分区频次降序取号，同频取小，预热或断档期排除。'
          : '回顾性对照，不代表未来概率。'
      }}
      实验不记账。</small
    >
    <p v-if="error" class="error">{{ error }}</p>
  </section>
  <template v-if="report">
    <section class="panel stack">
      <div class="between wrap">
        <h2>历史命中分布</h2>
        <div class="row wrap">
          <button class="link" @click="save">保存报告</button
          ><button
            class="border"
            @click="download('实验报告.json', JSON.stringify(report, null, 2)).catch(problem)"
          >
            导出报告
          </button>
        </div>
      </div>
      <p class="strip warn" v-if="archived">对应的历史档案已有修订或当前未载入。下方保留原计算结果。</p>
      <p>
        {{ report.cfg.mode }} · 有效 {{ report.details.length }} / {{ report.samples.length }} 期 · 随机种子
        {{ report.cfg.seed }} · {{ report.cfg.repeat }} 组对照
      </p>
      <Chart
        :labels="report.observed.map((_, i) => i + ' ' + (game.b ? game.unit : '位'))"
        label="实验组"
        :values="report.observed"
        :other="report.mean"
        @pick="(i) => (filter = i)"
      />
      <div class="scroll">
        <table>
          <thead>
            <tr>
              <th>命中{{ game.b ? game.unit : '位置' }}</th>
              <th>实验组</th>
              <th>随机均值</th>
              <th>随机组中间 95% 范围</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(num, i) in report.observed">
              <td>
                <button class="link" @click="filter = i">{{ i }} 个</button>
              </td>
              <td>{{ num }} 期</td>
              <td>{{ report.mean[i] }}</td>
              <td>{{ report.bounds[i].join(' – ') }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <div class="strip">图表只比较命中个数。逐期结果另列后区，历史结果不能预测下一期。</div>
    </section>
    <section class="panel stack">
      <div class="between wrap">
        <h3>逐期明细 · {{ details?.length }} 期</h3>
        <button
          class="link"
          v-if="filter >= 0 || level"
          @click="
            filter = -1;
            level = '';
          "
        >
          取消筛选</button
        ><button class="link" @click="csv">导出全部 CSV</button>
      </div>
      <div class="row wrap">
        <button
          class="border"
          v-for="[name, n] in counts"
          :class="{ active: level === name }"
          @click="
            level = level === name ? '' : name;
            filter = -1;
          "
        >
          {{ name }} · {{ n }} 期
        </button>
      </div>
      <small>单式一倍，按当期规则回放。点击期号查看公告，结果不计入个人收支。</small>
      <div class="scroll drill">
        <table>
          <thead>
            <tr>
              <th>期号</th>
              <th>当期输入</th>
              <th>开奖</th>
              <th>命中</th>
              <th>奖级</th>
              <th>基础金额</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="r in details">
              <td>
                <button class="link" @click="openDraw(r.issue, r.version)">{{ r.issue }}</button>
              </td>
              <td>{{ r.input }}</td>
              <td>{{ r.result }}</td>
              <td>{{ r.front }}{{ game.b ? ' + ' + r.back : '' }}</td>
              <td>{{ r.Level || '—' }}</td>
              <td>{{ r.Amount == null ? '—' : money(r.Amount) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </template>
  <section class="panel stack">
    <h3>已保存的报告</h3>
    <small v-if="!reports.length">选择样本运行一次实验，即可保存并跨端查看。</small>
    <div v-for="r in reports" :key="r.ID" class="between">
      <button class="link" @click="show(r.Body.Text!)">{{ r.Body.Title }}</button
      ><button @click="update(r, undefined, true).catch(problem)">移除</button>
    </div>
  </section>
</template>
