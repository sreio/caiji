<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { Tickets, ArrowLeft } from '@element-plus/icons-vue';
import { api, app, tickets, latest, requireAccount, recorder, update, message, problem } from './app';
import { games, money, price, received, status, lineText, stamp, type Entry, type Ticket } from './domain';
import { table } from './export';
import Results from './Results.vue';
const game = ref(''),
  query = ref(''),
  year = ref(app.today.slice(0, 4)),
  month = ref(''),
  amount = ref(''),
  date = ref(app.today),
  editing = ref(-1),
  busy = ref(false),
  log = ref<{ version: number; body: Ticket; at: number }[]>([]);
const begin = ref(''),
  end = ref(''),
  claimed = ref(''),
  expanded = ref(false);
const state = (e: Entry) => status(e, latest(e.Body.Game));
const scoped = computed(() =>
  tickets.value.filter(
    (e) =>
      (!game.value || e.Body.Game === game.value) &&
      (!query.value ||
        e.Body.Issues.some((i) => i.includes(query.value)) ||
        e.Body.Note.includes(query.value))
  )
);
const entries = computed(() =>
  scoped.value.filter((e) => {
    if ((begin.value && e.Body.Date < begin.value) || (end.value && e.Body.Date > end.value)) return false;
    if (
      (claimed.value === '已登记' && !e.Body.Receipts.length) ||
      (claimed.value === '未登记' && e.Body.Receipts.length)
    )
      return false;
    if (app.filter === '回收站') return e.Body.Deleted;
    if (e.Body.Deleted) return false;
    const s = state(e);
    if (app.filter === '待核对') return ['待复核', '待核对'].includes(s);
    if (app.filter === '已核对') return ['已命中', '未中奖'].includes(s);
    if (app.filter === '已命中') return e.Results?.some((o) => o.Won);
    return app.filter === '全部记录' || s === app.filter;
  })
);
const current = computed(() => entries.value.find((e) => e.ID === app.selected) ?? entries.value[0]);
const prefix = computed(() => year.value + (month.value ? '-' + month.value : ''));
const ledger = computed(() =>
  scoped.value
    .filter((e) => !e.Body.Deleted)
    .flatMap((e) => [
      { date: e.Body.Date, kind: '购票', value: -e.Body.Cost, entry: e },
      ...e.Body.Receipts.map((r) => ({ date: r.Date, kind: '实收', value: r.Amount, entry: e }))
    ])
    .filter((r) => r.date.startsWith(prefix.value))
    .sort((a, b) => b.date.localeCompare(a.date))
);
const spend = computed(() => ledger.value.reduce((n, r) => n + Math.max(-r.value, 0), 0));
const income = computed(() => ledger.value.reduce((n, r) => n + Math.max(r.value, 0), 0));
const purchased = computed(() => ledger.value.filter((r) => r.kind === '购票').map((r) => r.entry));
const outstanding = computed(() =>
  purchased.value.filter((e) => !e.Body.Receipts.length && e.Results?.some((o) => o.Won))
);
const unsettled = computed(() =>
  purchased.value.filter((e) => e.Results?.some((o) => o.Partial || o.Reason))
);
const known = computed(() =>
  purchased.value.reduce((v, e) => v + (e.Results ?? []).reduce((sum, o) => sum + o.Cents, 0), 0)
);
const reset = () => {
  editing.value = -1;
  amount.value = '';
  date.value = app.today;
  log.value = [];
};
watch(() => current.value?.ID, reset);
watch(
  () => current.value?.Version,
  (now, before) => {
    if (now && before && now !== before && editing.value >= 0 && !busy.value) {
      reset();
      message('其他设备已修改此票，请重新选择要更正的实收', true);
    }
  }
);
watch([game, query, begin, end, claimed], () => (app.selected = ''));
watch(
  () => app.selected,
  (id) => {
    if (!id || entries.value.some((e) => e.ID === id)) return;
    const ticket = tickets.value.find((e) => e.ID === id);
    if (ticket && !ticket.Body.Deleted && app.filter === '全部记录') {
      game.value = query.value = begin.value = end.value = claimed.value = '';
    }
  }
);
const format = (amount: number) => (app.hide ? '••••' : money(amount));
async function modify(e: Entry, t: Ticket) {
  if (busy.value) return;
  busy.value = true;
  try {
    await update({ ...e, Body: t });
    reset();
    message('记录已更新');
  } catch (err) {
    problem(err);
  } finally {
    busy.value = false;
  }
}
function receipt(e: Entry, index: number) {
  const r = e.Body.Receipts.slice();
  try {
    if (index >= 0) {
      if (!confirm('删除这笔实收？')) return;
      r.splice(index, 1);
    } else {
      const value = { Date: date.value, Amount: price(amount.value) };
      if (!value.Amount || !date.value || date.value < e.Body.Date || date.value > app.today)
        throw Error('请核对日期和实收金额');
      if (editing.value >= 0) r.splice(editing.value, 1, value);
      else r.push(value);
    }
    void modify(e, { ...e.Body, Receipts: r });
  } catch (err) {
    problem(err);
  }
}
function trash(e: Entry) {
  if (
    !confirm(e.Body.Deleted ? '恢复这张票和关联收支？' : '移入回收站后，购票与实收将一起移出统计。确认吗？')
  )
    return;
  void modify(e, { ...e.Body, Deleted: !e.Body.Deleted });
}
async function revisions(e: Entry) {
  try {
    log.value = await api('versions', { ID: e.ID });
  } catch (err) {
    problem(err);
  }
}
function exportLedger() {
  if (!confirm('导出包含个人交易和号码，请妥善保管。')) return;
  table(
    '彩记-收支-' + prefix.value,
    [
      ['日期', '彩种', '期号', '类型', '金额（元）', '号码'],
      ...ledger.value.map((r) => [
        r.date,
        games[r.entry.Body.Game].name,
        r.entry.Body.Issues.join(' '),
        r.kind,
        r.value / 100,
        r.entry.Body.Lines.map(lineText).join('; ')
      ])
    ],
    true
  ).catch(problem);
}
</script>
<template>
  <section v-if="!app.account" class="panel empty">
    <h2>让记录在各设备之间同步</h2>
    <p>登录后可查看每期对照、保存购票和登记实收。</p>
    <button class="primary" @click="requireAccount()">{{ app.ready ? '登录' : '初始化账户' }}</button>
  </section>
  <template v-else>
    <div class="tabs">
      <button
        v-for="f in ['全部记录', '待开奖', '待核对', '已核对', '已命中', '收支统计', '回收站']"
        :key="f"
        :class="{ selected: app.filter === f }"
        @click="
          app.filter = f;
          app.selected = '';
        "
      >
        {{ f }}
      </button>
    </div>
    <div class="filters row wrap">
      <select v-model="game" aria-label="票夹彩种">
        <option value="">全部彩种</option>
        <option v-for="(g, k) in games" :key="k" :value="k">{{ g.name }}</option></select
      ><input v-model.trim="query" placeholder="搜索期号或备注" aria-label="搜索票据" />
      <template v-if="app.filter === '收支统计'"
        ><input v-model="year" class="yr" placeholder="年度" aria-label="年度" maxlength="4" /><select
          v-model="month"
          aria-label="月份"
        >
          <option value="">全年</option>
          <option v-for="n in 12" :value="String(n).padStart(2, '0')">{{ n }}月</option></select
        ><button class="border" @click="exportLedger">导出表格</button></template
      >
      <button v-else class="link" @click="expanded = !expanded">
        更多筛选{{ begin || end || claimed ? ' · 已启用' : '' }}
      </button>
    </div>
    <div v-if="expanded && app.filter !== '收支统计'" class="row filters wrap">
      <label>购票开始<input type="date" v-model="begin" /></label
      ><label>购票截止<input type="date" v-model="end" /></label>
      <label
        >实收<select v-model="claimed">
          <option value="">不限</option>
          <option>已登记</option>
          <option>未登记</option>
        </select></label
      >
      <button class="link" @click="game = query = begin = end = claimed = ''">重置筛选</button>
    </div>
    <section v-if="app.filter === '收支统计'" class="panel stack">
      <div class="metrics">
        <div>
          实付<b>{{ format(spend) }}</b>
        </div>
        <div>
          实收<b>{{ format(income) }}</b>
        </div>
        <div>
          现金差额<b>{{ income < spend ? '−' : '' }}{{ format(Math.abs(income - spend)) }}</b>
        </div>
      </div>
      <p>按实际购买日和收款日统计。未兑奖的预计金额不计入。</p>
      <div class="strip">
        <b>期间购票 {{ purchased.length }} 张 · 已知奖金 {{ format(known) }}</b>
        <p>
          含 {{ unsettled.length }} 张尚有待核信息，{{ outstanding.length }}
          张已有命中但未登记实收。以下为实际流水。
        </p>
      </div>
      <button
        v-for="(row, i) in ledger"
        :key="i"
        class="between ledger-row"
        @click="
          app.filter = '全部记录';
          app.selected = row.entry.ID;
        "
      >
        <div class="column">
          {{ games[row.entry.Body.Game].name }} · {{ row.kind
          }}<small>{{ row.date }}　{{ row.entry.Body.Issues.join('、') }}</small>
        </div>
        <b>{{ row.value < 0 ? '−' : '+' }}{{ format(Math.abs(row.value)) }}</b>
      </button>
      <p v-if="!ledger.length" class="empty">此范围暂无收支</p>
    </section>
    <section v-else-if="!entries.length" class="panel empty">
      <h3>当前筛选下暂无票据</h3>
      <p>可放宽筛选条件或补录已有的纸票。</p>
      <button class="primary" @click="recorder()">录入彩票</button>
    </section>
    <div v-else class="wallet" :class="{ chosen: !!app.selected }">
      <section class="panel ticketlist">
        <div class="between">
          <h3>{{ app.filter }}</h3>
          <small>{{ entries.length }} 张</small>
        </div>
        <button
          class="ticketrow"
          v-for="e in entries"
          :key="e.ID"
          :class="{ chosen: e.ID === current?.ID }"
          @click="app.selected = e.ID"
        >
          <Tickets />
          <div class="column">
            <b>{{ games[e.Body.Game].name }}</b
            ><small
              >{{ e.Body.Issues[0] }}
              {{ e.Body.Issues.length > 1 ? '等 ' + e.Body.Issues.length + ' 期' : '' }}</small
            >
          </div>
          <div class="column right">
            <b>{{ format(e.Body.Cost) }}</b
            ><span class="badge" :class="{ warn: state(e).startsWith('待') }">{{ state(e) }}</span>
          </div>
        </button>
      </section>
      <section v-if="current" class="panel ticket stack" :key="current.ID">
        <button class="link mobile-back" @click="app.selected = ''"><ArrowLeft /> 返回票夹</button>
        <div class="between wrap">
          <h2>{{ games[current.Body.Game].name }} · {{ current.Body.Issues.length }} 期</h2>
          <span class="badge">{{ state(current) }}</span>
        </div>
        <small
          >购买于 {{ current.Body.Date }}　{{ current.Body.Lines.length }} 行 ·
          {{ current.Body.Multiple }} 倍{{ current.Body.Extra ? ' · 追加' : '' }}　实付
          {{ format(current.Body.Cost) }}</small
        >
        <p v-if="current.Body.Note">{{ current.Body.Note }}</p>
        <div class="row wrap">
          <button class="link" v-if="!current.Body.Deleted" @click="recorder(current)">编辑记录</button
          ><button class="link" @click="revisions(current)">修订历史</button
          ><button class="link right" @click="trash(current)" :disabled="busy">
            {{ current.Body.Deleted ? '恢复' : '移入回收站' }}
          </button>
        </div>
        <div v-if="log.length" class="strip">
          <details v-for="v in log" :key="v.version">
            <summary>
              v{{ v.version }} · {{ stamp(v.at) }} · {{ format(v.body.Cost) }} · 实收
              {{ format(received(v.body)) }} · {{ v.body.Note }}
            </summary>
            <p>
              {{ games[v.body.Game].name }} · {{ v.body.Issues.join('、') }} · {{ v.body.Multiple }} 倍
              {{ v.body.Deleted ? '已移入回收站' : '' }}
            </p>
            <p v-for="line in v.body.Lines">{{ lineText(line) }}</p>
            <p v-for="r in v.body.Receipts">{{ r.Date }} · {{ format(r.Amount) }}</p>
          </details>
          <button class="link" @click="log = []">收起</button>
        </div>
        <Results :results="current.Results || []" :lines="current.Body.Lines" />
        <template v-if="!current.Body.Deleted">
          <div class="between">
            <h3>实际兑奖</h3>
            <strong>{{ format(received(current.Body)) }}</strong>
          </div>
          <div class="row wrap" v-for="(r, i) in current.Body.Receipts" :key="i">
            {{ r.Date }}　{{ format(r.Amount)
            }}<button
              class="link"
              @click="
                editing = i;
                amount = String(r.Amount / 100);
                date = r.Date;
              "
            >
              更正</button
            ><button @click="receipt(current, i)">移除</button>
          </div>
          <form class="fields" @submit.prevent="receipt(current, -1)">
            <label
              >到账日期<input
                type="date"
                required
                :min="current.Body.Date"
                :max="app.today"
                v-model="date" /></label
            ><label
              >实收金额（元）<input inputmode="decimal" v-model="amount" required placeholder="0.00" /></label
            ><button class="border" :disabled="busy">{{ editing < 0 ? '登记实收' : '保存更正' }}</button>
          </form>
          <button v-if="editing >= 0" class="link" @click="reset">取消更正</button>
          <small>请以实际收款为准。更改开奖资料不会改写实收。</small>
        </template>
      </section>
    </div>
  </template>
</template>
