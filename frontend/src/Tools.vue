<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { Star, Delete } from '@element-plus/icons-vue';
import {
  app,
  game,
  navigate,
  remember,
  temporary,
  recorder,
  requireAccount,
  saved,
  message,
  problem,
  update
} from './app';
import { games, randomLine, lineText, textNumbers, parseLine, type Line } from './domain';
import Balls from './Balls.vue';
const tab = ref('随机推荐'),
  groups = ref(3),
  distinct = ref(true),
  include = ref(''),
  exclude = ref(''),
  start = ref(''),
  end = ref(''),
  odd = ref(''),
  batch = ref<Line[]>([]),
  last = ref<Line[]>([]),
  error = ref(''),
  raw = ref(''),
  copyText = ref('');
const fav = computed(() => saved.value.filter((e) => e.Kind === 'favorite' && e.Body.Game === app.game));
const comparison = computed(() => {
  if (!raw.value.trim()) return '';
  try {
    const [a, b] = raw.value
      .trim()
      .split('\n')
      .map((l) => parseLine(l, app.game));
    if (!b) return '请填写两行号码';
    if (game.value.b)
      return (
        '前区相同 ' +
        (a.Front.filter((n) => b.Front.includes(n)).join(' ') || '无') +
        ' · 后区相同 ' +
        (a.Back.filter((n) => b.Back.includes(n)).join(' ') || '无')
      );
    return (
      '相同位置 ' +
      (a.Front.map((v, i) => (b.Front[i] === v ? i + 1 : 0))
        .filter(Boolean)
        .join('、') || '无')
    );
  } catch (e) {
    return (e as Error).message;
  }
});
watch([() => app.game, tab], () => {
  batch.value = [];
  last.value = [];
  raw.value = '';
  error.value = '';
  include.value = exclude.value = start.value = end.value = odd.value = copyText.value = '';
});
function generate() {
  error.value = '';
  try {
    if (!Number.isInteger(groups.value) || groups.value < 1 || groups.value > 100)
      throw Error('生成组数限制为 1 至 100');
    const filter = tab.value === '条件筛选',
      f = filter ? textNumbers(include.value) : [],
      x = filter ? textNumbers(exclude.value) : [];
    if (
      filter &&
      (!/^\d*$/.test(start.value) ||
        !/^\d*$/.test(end.value) ||
        (start.value && end.value && Number(start.value) > Number(end.value)))
    )
      throw Error('和值须为非负整数，下限不能大于上限');
    const a: Line[] = [],
      used = new Set<string>();
    const rng = () => crypto.getRandomValues(new Uint32Array(1))[0] / 4294967296;
    for (let i = 0; i < 10000 && a.length < groups.value; i++) {
      const line = randomLine(app.game, rng, f, x),
        sum = line.Front.reduce((v, n) => v + n, 0);
      if (
        filter &&
        ((start.value !== '' && sum < +start.value) ||
          (end.value !== '' && sum > +end.value) ||
          (odd.value !== '' && line.Front.filter((n) => n % 2).length !== +odd.value))
      )
        continue;
      const text = lineText(line);
      if (distinct.value && used.has(text)) continue;
      a.push(line);
      used.add(text);
    }
    last.value = batch.value;
    batch.value = a;
    if (a.length < groups.value)
      error.value = '已达筛选上限，只生成 ' + a.length + ' 组，请检查条件或放宽范围';
  } catch (e) {
    error.value = (e as Error).message;
  }
}
function study(l: Line) {
  app.trial = lineText(l);
  navigate('历史实验');
}
async function copy() {
  copyText.value = batch.value.map(lineText).join('\n');
  try {
    await navigator.clipboard.writeText(copyText.value);
    message('号码已复制');
    copyText.value = '';
  } catch {
    message('请手动复制下方文字');
  }
}
</script>
<template>
  <div class="tabs">
    <button
      v-for="t in ['随机推荐', '条件筛选', '号码核对', '已收藏']"
      :key="t"
      :class="{ selected: tab === t }"
      @click="tab = t"
    >
      {{ t }}
    </button>
  </div>
  <div class="strip">随机生成仅供参考，不提高中奖概率。收藏与购票记录分开保存。</div>
  <div class="tools-grid">
    <section class="panel stack">
      <h2>{{ tab === '已收藏' ? '筛选' : '号码设置' }}</h2>
      <label
        >彩种<select v-model="app.game">
          <option v-for="(g, k) in games" :value="k">{{ g.name }}</option>
        </select></label
      >
      <template v-if="['随机推荐', '条件筛选'].includes(tab)">
        <div class="between">
          <label>组数<input type="number" min="1" max="100" v-model.number="groups" /></label
          ><label class="check"><input type="checkbox" v-model="distinct" />整组去重</label>
        </div>
        <template v-if="tab === '条件筛选'">
          <template v-if="game.b"
            ><label>锁定{{ game.unit }}<input v-model="include" placeholder="空格分隔" /></label
            ><label>排除{{ game.unit }}<input v-model="exclude" placeholder="空格分隔" /></label
          ></template>
          <div class="fields">
            <label
              >{{ game.unit }}和值下限<input v-model="start" inputmode="numeric" pattern="[0-9]*" /></label
            ><label>上限<input v-model="end" inputmode="numeric" /></label>
          </div>
          <label
            >奇数个数<select v-model="odd">
              <option value="">不限</option>
              <option v-for="n in game.n + 1" :value="String(n - 1)">{{ n - 1 }}</option>
            </select></label
          >
        </template>
        <button class="primary wide" @click="generate">
          {{ tab === '条件筛选' ? '按条件生成' : '随机生成' }}
        </button>
        <p v-if="error" class="error">{{ error }}</p>
      </template>
      <button v-else-if="tab === '号码核对'" class="primary" @click="temporary()">按期号查奖</button>
      <small v-else>收藏只保存候选号码。选中后可做历史实验，或核实纸票后补记。</small>
    </section>
    <section class="panel stack">
      <template v-if="tab === '已收藏'">
        <h2>已收藏 · {{ fav.length }}</h2>
        <button v-if="!app.account" class="link" @click="requireAccount()">登录查看</button>
        <p v-else-if="!fav.length" class="empty">点击候选号码右侧的星标即可收藏。</p>
        <div class="stack ticket-line" v-for="e in fav" :key="e.ID">
          <Balls :row="e.Body.Lines![0]" class="medium" />
          <div class="row wrap">
            <button class="link" @click="study(e.Body.Lines![0])">历史实验</button>
            <button class="link" @click="recorder(null, e.Body.Lines)">录入已购票</button
            ><button
              class="icon right"
              aria-label="取消收藏"
              @click="update(e, undefined, true).catch(problem)"
            >
              <Delete />
            </button>
          </div></div
      ></template>
      <template v-else-if="tab === '号码核对'"
        ><h2>两组号码比较</h2>
        <textarea v-model="raw" placeholder="每行一组，分区使用 +，共两行" rows="4" />
        <p>{{ comparison }}</p></template
      >
      <template v-else>
        <div class="between">
          <h2>候选号码</h2>
          <small>共 {{ batch.length }} 组</small>
        </div>
        <p v-if="!batch.length" class="empty">选择彩种和组数，再生成候选号码。</p>
        <div class="stack ticket-line" v-for="(l, i) in batch" :key="i">
          <div class="between wrap">
            <Balls :row="l" class="medium" /><button
              aria-label="收藏"
              class="icon"
              :disabled="fav.some((e) => e.Body.Title === lineText(l))"
              @click="remember('favorite', { Game: app.game, Title: lineText(l), Lines: [l] }).catch(problem)"
            >
              <Star />
            </button>
          </div>
          <button class="link" @click="study(l)">用于历史实验 →</button>
        </div>
        <div class="row wrap">
          <button v-if="batch.length" class="border" @click="copy">复制号码</button
          ><button
            v-if="last.length"
            class="link"
            @click="
              batch = last;
              last = [];
            "
          >
            恢复上一批
          </button>
        </div>
        <textarea v-if="copyText" readonly :value="copyText"></textarea>
      </template>
    </section>
  </div>
</template>
