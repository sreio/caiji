<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { app, api, id, requireAccount, tickets, update, wallet, message } from './app';
import {
  games,
  issueList,
  lineText,
  parseLine,
  countLines,
  money,
  price,
  type Ticket,
  type Game,
  type Outcome,
  type Line
} from './domain';
import Results from './Results.vue';
import Balls from './Balls.vue';
const edit = app.editing,
  old = edit?.Body;
const trial = ref(app.modal === '号码核对');
const type = ref<Game>(old?.Game || app.game),
  g = computed(() => games[type.value]);
const mode = ref(old?.Lines[0]?.Mode || 'single');
const date = ref(old?.Date || app.today),
  issues = ref(old?.Issues.join(', ') || app.checkIssue);
const raw = ref((old?.Lines || app.draft).map(lineText).join('\n'));
const multiple = ref(old?.Multiple || 1),
  extra = ref(old?.Extra || false),
  note = ref(old?.Note || '');
const error = ref(''),
  cost = ref(old ? String(old.Cost / 100) : ''),
  results = ref<Outcome[]>([]),
  ocr = ref(''),
  working = ref(false),
  review = ref(false);
const key = edit?.ID || id();
const printedRate = ref(old?.PrintedRate ?? 0);
const printedPromo = computed(
  () =>
    type.value === 'dlt' &&
    extra.value &&
    issues.value
      .split(/[\s,，、]+/)
      .some((issue) => /^23\d{3}$/.test(issue) && issue >= '23039' && issue <= '23059')
);
watch(printedPromo, (show) => {
  if (!show) printedRate.value = 0;
});
const changed = computed(() =>
  edit ? tickets.value.find((t) => t.ID === edit.ID && t.Version !== edit.Version) : undefined
);
let request = id();
watch(type, () => {
  mode.value = 'single';
  extra.value = false;
  issues.value = '';
});
watch([type, mode, date, issues, raw, multiple, extra, note, cost, printedRate], () => {
  app.dirty = true;
  results.value = [];
  request = id();
  error.value = '';
});
const parsed = computed(() => {
  const lines: Line[] = [],
    err: string[] = [];
  raw.value.split('\n').forEach((s, i) => {
    if (!s.trim()) return;
    try {
      lines.push(parseLine(s, type.value, mode.value));
    } catch (e) {
      err.push('第 ' + (i + 1) + ' 行 · ' + (e as Error).message);
    }
  });
  return { lines, err };
});
const count = computed(() => countLines(parsed.value.lines, type.value));
const suggested = computed(
  () =>
    count.value *
    (extra.value ? 3 : 2) *
    multiple.value *
    Math.max(1, issues.value.trim().split(/[\s,，、]+/).length)
);
async function submit() {
  if (app.pending || working.value) return;
  error.value = '';
  try {
    if (changed.value) throw Error('另一台设备已更新，当前输入仍保留。请先复制修改，再关闭并重新打开记录。');
    const a = parsed.value;
    if (!a.lines.length || a.err.length || a.lines.length > 100) throw Error('请正确填写 1 至 100 行号码');
    if (!Number.isInteger(multiple.value) || multiple.value < 1) throw Error('请检查倍数');
    const t: Ticket = {
      Game: type.value,
      Date: date.value,
      Issues: issueList(issues.value, type.value),
      Lines: a.lines,
      Note: note.value,
      Multiple: multiple.value,
      Extra: extra.value,
      PrintedRate: printedPromo.value ? printedRate.value : 0,
      Deleted: false,
      Cost: trial.value ? 0 : price(cost.value || String(suggested.value)),
      Receipts: old?.Receipts || []
    };
    if (review.value) throw Error('请先核对识别文字，确认票面无误');
    app.pending = true;
    if (trial.value) {
      results.value = await api<Outcome[]>('check', t);
      return;
    }
    if (t.Cost !== suggested.value * 100 && !confirm('实付金额与按注数计算的金额不同。确认按票面实付保存？'))
      return;
    const same = tickets.value.some(
      (e) =>
        !e.Body.Deleted &&
        e.ID !== key &&
        e.Body.Game === t.Game &&
        e.Body.Issues.join() === t.Issues.join() &&
        e.Body.Lines.map(lineText).join() === t.Lines.map(lineText).join() &&
        e.Body.Cost === t.Cost
    );
    if (same && !confirm('票夹里已有相似记录，确实是另一张票吗？')) return;
    if (old?.Receipts.length && !confirm('此票已有实收，更改后请重新核对实收记录。继续吗？')) return;
    await update(
      { ID: key, Version: edit?.Version || 0, Kind: 'ticket', At: 0, Body: t, Results: null },
      request
    );
    app.dirty = false;
    app.modal = '';
    app.game = t.Game;
    wallet('全部记录', key);
    message('已保存到我的票夹');
  } catch (e) {
    error.value = (e as Error).message;
  } finally {
    app.pending = false;
  }
}
async function readPhoto(file?: File) {
  if (!file || working.value) return;
  if (!file.type.startsWith('image/') || file.size > 12 * 1024 * 1024) {
    error.value = '请选择小于 12 MB 的票面图片';
    return;
  }
  working.value = true;
  error.value = '';
  try {
    const { createWorker, OEM, PSM } = await import('tesseract.js');
    const root = new URL('/ocr/', location.href).href;
    const worker = await createWorker('eng', OEM.LSTM_ONLY, {
      workerPath: root + 'worker.min.js',
      corePath: root + 'tesseract-core-lstm.wasm.js',
      langPath: root,
      workerBlobURL: false,
      cacheMethod: 'none'
    });
    try {
      await worker.setParameters({
        tessedit_char_whitelist: '0123456789 +,#',
        tessedit_pageseg_mode: PSM.SINGLE_BLOCK
      });
      const { data } = await worker.recognize(file);
      ocr.value = data.text.trim();
      if (!ocr.value) throw Error();
      review.value = true;
    } finally {
      await worker.terminate();
    }
  } catch {
    error.value = '图片无法识别，请裁剪到票面号码区域或改为手动输入';
  } finally {
    working.value = false;
  }
}
function applyOCR() {
  const candidates = ocr.value.split('\n').filter((s) => {
    try {
      parseLine(s, type.value, mode.value);
      return true;
    } catch {
      return false;
    }
  });
  if (!candidates.length) {
    error.value = '没有格式完整的号码行，请修正后重试';
    return;
  }
  raw.value = [raw.value, ...candidates].filter(Boolean).join('\n');
  ocr.value = '';
  review.value = true;
}
function useCheck() {
  if (!app.account) return;
  trial.value = false;
  results.value = [];
  app.modal = '录入彩票';
}
</script>
<template>
  <form
    class="stack"
    @submit.prevent="submit"
    @drop.prevent="readPhoto($event.dataTransfer?.files[0])"
    @dragover.prevent
  >
    <div v-if="changed" class="strip warn">
      <b>其他设备已{{ changed.Body.Deleted ? '删除此票' : '更新至 v' + changed.Version }}</b>
      <p>
        当前输入未覆盖。请复制修改后重新打开。最新记录为{{ games[changed.Body.Game].name }}，{{
          changed.Body.Issues.join('、')
        }}
        期，{{ changed.Body.Multiple }} 倍，实付 {{ money(changed.Body.Cost) }}，备注
        {{ changed.Body.Note || '无' }}。
      </p>
      <p v-for="l in changed.Body.Lines">{{ lineText(l) }}</p>
    </div>
    <div class="fields">
      <label
        >彩种<select v-model="type">
          <option v-for="(item, k) in games" :key="k" :value="k">{{ item.name }}</option>
        </select></label
      >
      <label v-if="g.n === 3"
        >玩法<select v-model="mode">
          <option value="single">{{ type === 'fc3d' ? '单选' : '直选' }}</option>
          <option value="group3">组选 3</option>
          <option value="group6">组选 6</option>
        </select></label
      >
      <label v-if="!trial">购买日期<input type="date" v-model="date" :max="app.today" required /></label>
    </div>
    <label
      >票面期号<input
        v-model="issues"
        required
        :placeholder="g.digits + ' 位完整期号，多期用逗号分隔'"
        list="recent"
    /></label>
    <datalist id="recent">
      <option v-for="d in app.histories[type]?.list.slice(0, 30)" :key="d.Issue" :value="d.Issue">
        {{ d.Date }}
      </option>
    </datalist>
    <div class="between">
      <b>我的号码</b
      ><label class="link upload"
        >{{ working ? '本机识别中…' : '照片识别'
        }}<input
          type="file"
          accept="image/*"
          :disabled="working"
          @change="readPhoto(($event.target as HTMLInputElement).files?.[0])"
      /></label>
    </div>
    <small
      >图片仅在设备内识别，建议裁到号码区。每行一注，可粘贴多行。{{
        g.b ? '用 + 分区，复式直接多填号码，胆码 # 拖码。' : '位数与顺序按票面填写，保留开头的 0。'
      }}</small
    >
    <template v-if="ocr"
      ><label>识别原文 · 请校正后提取<textarea v-model="ocr" rows="4"></textarea></label>
      <div class="row">
        <button type="button" class="border" @click="applyOCR">提取格式正确的行</button
        ><button
          type="button"
          @click="
            ocr = '';
            review = false;
          "
        >
          放弃识别
        </button>
      </div></template
    >
    <textarea
      v-model="raw"
      aria-label="我的号码"
      class="numbers"
      :placeholder="
        type === 'ssq'
          ? '例如 02 07 11 18 24 31 + 09'
          : type === 'dlt'
            ? '例如 01 03 07 22 35 + 02 05'
            : g.n === 5
              ? '00102'
              : '001'
      "
      rows="3"
      required
      maxlength="12000"
    ></textarea>
    <div v-if="parsed.err.length" class="error">{{ parsed.err[0] }}</div>
    <Balls v-for="(line, i) in parsed.lines.slice(0, 4)" :row="line" :key="i" />
    <label v-if="review" class="check"
      ><input
        type="checkbox"
        :checked="false"
        @change="review = false"
      />已核对原票、期号、玩法和所有号码</label
    >
    <div class="fields">
      <label
        >倍数<input type="number" min="1" max="9999" step="1" v-model.number="multiple" required
      /></label>
      <label v-if="!trial"
        >实付金额（元）<input inputmode="decimal" v-model="cost" :placeholder="String(suggested)"
      /></label>
      <label v-if="type === 'dlt'" class="check"><input type="checkbox" v-model="extra" />追加</label>
    </div>
    <label v-if="printedPromo"
      >2023 年固定奖派奖 · 查看纸票宣传栏
      <select v-model.number="printedRate">
        <option :value="0">未确认，保留待核</option>
        <option :value="50">票面 1.5 倍（另派 50%）</option>
        <option :value="100">票面 2 倍（另派 100%）</option>
        <option :value="-1">活动前已购，不参与固定奖派奖</option>
      </select>
    </label>
    <small v-if="type === 'dlt'">按单张、单期核对派奖。请录全同一张票的所有号码，不要合并多张纸票。</small>
    <label v-if="!trial">备注<input v-model="note" maxlength="300" placeholder="可选" /></label>
    <div v-if="!trial" class="between">
      <small>每期 {{ count }} 注 · {{ multiple }} 倍 · 推算总额</small><b>{{ money(suggested * 100) }}</b>
    </div>
    <p v-else class="strip">本次为临时核对，不写入个人收支。</p>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <button type="submit" class="primary wide" :disabled="app.pending || working">
      {{ app.pending ? '请稍候…' : trial ? '核对号码' : edit ? '保存更改' : '确认已购，保存到票夹' }}
    </button>
    <Results v-if="results.length" :results="results" :lines="parsed.lines" />
    <button v-if="results.length && app.account" type="button" class="border" @click="useCheck">
      补录为已购票
    </button>
    <small>请保留纸票，核对结果以当期官方公告和实际兑奖为准。</small>
  </form>
</template>
