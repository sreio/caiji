<script setup lang="ts">
import { ref, computed } from 'vue';
import { api, app, desk, id, refresh, requireAccount, problem, message, sync } from './app';
import { games, stamp, holes, type Game, type Item } from './domain';
import { download } from './export';
const addr = ref(app.address),
  kind = ref<Game>(app.game),
  page = ref(1),
  end = ref(4),
  importList = ref<Item[]>([]),
  duplicates = ref(0),
  incoming = ref(false),
  flag = ref(localStorage.getItem('notify') === '1');
const current = computed(() => app.histories[kind.value]);
const submitting = ref(false);
const jobs = computed(() => Object.fromEntries(app.backfill.map((p) => [p.Game, p] as const)));
const running = computed(() => app.backfill.some((p) => p.State === 'running'));
const failed = computed(() => app.backfill.some((p) => p.State === 'failed'));
const paused = computed(() => app.backfill.some((p) => p.State === 'paused'));
const changes = computed(() => app.backfill.reduce((n, p) => n + p.Changed, 0));
const done = computed(() => app.backfill.filter((p) => p.State === 'done').length);
const stateNames = { running: '补档中', paused: '已暂停', failed: '待重试', done: '已完成' };
async function control(action: 'start' | 'pause' | 'resume' | 'rescan') {
  if (submitting.value || !requireAccount()) return;
  submitting.value = true;
  try {
    await api('backfill', { Action: action });
    await refresh();
    message(
      action === 'pause'
        ? '已暂停，进度已保留'
        : action === 'resume'
          ? '继续从上次的页码拉取'
          : '已启动五彩种历史补档'
    );
  } catch (e) {
    problem(e);
  } finally {
    submitting.value = false;
  }
}
async function connect() {
  try {
    await desk()!.Connect(addr.value);
    location.reload();
  } catch (e) {
    problem(e);
  }
}
async function leave() {
  try {
    await api('logout');
    location.reload();
  } catch (e) {
    problem(e);
  }
}
async function backup() {
  if (confirm('包含私人票据、实收、收藏和报告，仅保存到可信位置。继续吗？'))
    await download(
      '彩记-' + app.today + '.json',
      JSON.stringify(
        { format: 'caiji-1', items: app.items.map(({ ID, Kind, Body }) => ({ ID, Kind, Body })) },
        null,
        2
      )
    );
}
async function preview(file?: File) {
  if (!file) return;
  importList.value = [];
  incoming.value = false;
  duplicates.value = 0;
  try {
    if (file.size > 64 * 1024 * 1024) throw Error('文件超过 64 MB，请使用整库恢复');
    const data = JSON.parse(await file.text());
    if (data.format !== 'caiji-1' || !Array.isArray(data.items)) throw Error('仅支持彩记导出的数据包');
    const all = new Set(app.items.map((e) => e.ID));
    for (const e of data.items) {
      if (
        !e.ID ||
        !['ticket', 'favorite', 'report'].includes(e.Kind) ||
        !e.Body ||
        !Object.hasOwn(games, e.Body.Game)
      )
        throw Error('记录结构不正确');
      if (e.Kind === 'report') {
        const r = JSON.parse(e.Body.Text);
        if (
          !Array.isArray(r.details) ||
          !r.samples?.length ||
          !r.observed?.length ||
          !r.bounds ||
          r.cfg?.game !== e.Body.Game
        )
          throw Error('报告损坏');
      }
      if (all.has(e.ID)) {
        duplicates.value++;
        continue;
      }
      all.add(e.ID);
      importList.value.push(e);
    }
    incoming.value = true;
  } catch (e) {
    problem(e);
  }
}
const restoring = ref(false);
async function restore() {
  if (restoring.value) return;
  restoring.value = true;
  let done = 0;
  try {
    while (importList.value.length) {
      const batch = importList.value
        .slice(0, 20)
        .map((e) => ({ ID: e.ID, Kind: e.Kind, Request: id(), Body: e.Body, Version: 0 }));
      await api('save', batch);
      importList.value.splice(0, batch.length);
      done += batch.length;
    }
    incoming.value = false;
    message('已导入 ' + done + ' 条');
  } catch (e) {
    message('本次成功 ' + done + ' 条。请重新选择文件，自动跳过已导入记录。' + (e as Error).message, true);
  } finally {
    await refresh(true);
    restoring.value = false;
  }
}
async function notify() {
  try {
    if (flag.value && (!('Notification' in window) || (await Notification.requestPermission()) !== 'granted'))
      throw Error('本机通知暂不可用，仍可在消息中心查看');
    localStorage.setItem('notify', flag.value ? '1' : '0');
  } catch (e) {
    flag.value = false;
    problem(e);
  }
}
async function revoke(device: number) {
  try {
    await api('revoke', { Device: device });
    await refresh(true);
  } catch (e) {
    problem(e);
  }
}
function hide() {
  app.hide = !app.hide;
  localStorage.setItem('hide', app.hide ? '1' : '0');
}
</script>
<template>
  <div class="settings">
    <section class="panel stack">
      <h2>账户与同步</h2>
      <p>
        {{ app.online ? '服务已连接' : '尚未连接' }} · {{ app.account ? '个人账户已登录' : '未登录' }} ·
        在线时每 5 秒检查更新
      </p>
      <template v-if="desk()"
        ><label>同步服务地址<input v-model="addr" placeholder="https://…" /></label>
        <div class="row">
          <button class="border" @click="connect">切换服务</button
          ><button class="link" @click="addr = 'http://127.0.0.1:17939'">填入本机地址</button>
        </div>
        <small>跨设备共用票夹时，各端需要连接同一台常开服务器。切换后需重新登录。</small></template
      >
      <p v-else>
        当前站点 · {{ app.local ? '本机服务' : '共享服务' }}。桌面客户端填入同一个 HTTPS 地址即可同步。
      </p>
      <button v-if="!app.account" class="primary" @click="requireAccount()">
        {{ app.ready ? '登录' : '设置私人密码' }}
      </button>
      <template v-else>
        <label class="check"
          ><input type="checkbox" :checked="app.hide" @change="hide" />隐藏票夹列表和收支金额</label
        >
        <label class="check"
          ><input type="checkbox" v-model="flag" @change="notify" />此设备打开页面时发送脱敏通知</label
        >
        <h3>已登录设备</h3>
        <div class="between" v-for="d in app.devices">
          <div>
            {{ d.name }} {{ d.me ? '· 当前设备' : '' }}<small class="block">{{ stamp(d.at) }}</small>
          </div>
          <button v-if="!d.me" class="link" @click="revoke(d.id)">撤销</button>
        </div>
        <button class="border" @click="leave">退出登录</button>
      </template>
    </section>
    <section class="panel stack">
      <h2>数据来源</h2>
      <p>中国福彩网 · 中国体彩网</p>
      <section class="backfill stack">
        <div class="between wrap">
          <h3>全部历史开奖</h3>
          <small v-if="app.backfill.length" role="status"
            >已完成 {{ done }} / {{ app.backfill.length }} 个彩种 · 新增或修订 {{ changes }} 期</small
          >
        </div>
        <small
          >五个彩种轮流拉取，每页间隔至少 5
          秒。可关闭网页，服务停止后下次启动将接着拉取。覆盖范围以来源实际提供为准。</small
        >
        <p v-if="app.account && !app.supportsBackfill" class="error">
          共享服务版本较旧，升级服务端即可一键补档。
        </p>
        <div class="row wrap" v-else>
          <button
            v-if="!app.backfill.length"
            class="primary wide"
            :disabled="submitting || app.syncing"
            @click="control('start')"
          >
            {{ app.account ? '一键拉取全部历史' : '登录后拉取全部历史' }}
          </button>
          <button v-if="running" class="border" :disabled="submitting" @click="control('pause')">
            暂停补档
          </button>
          <button
            v-if="paused || failed"
            class="primary"
            :disabled="submitting || app.syncing"
            @click="control('resume')"
          >
            {{ paused ? '继续补档' : '重试失败彩种' }}
          </button>
          <button
            v-if="done === 5"
            class="border"
            :disabled="submitting || app.syncing"
            @click="control('rescan')"
          >
            重新核查全部历史
          </button>
        </div>
      </section>
      <button
        v-for="(g, k) in games"
        :key="k"
        class="source job"
        :class="{ active: kind === k }"
        @click="kind = k"
      >
        <div class="between">
          <div class="column">
            {{ g.name
            }}<small
              >{{ app.histories[k]?.list.at(-1)?.Issue }} – {{ app.histories[k]?.list[0]?.Issue }}</small
            >
          </div>
          <div class="column right">
            {{ app.histories[k]?.list.length || 0 }} 期<small>{{
              app.histories[k]?.error ? '上次失败' : stamp(app.histories[k]?.last || 0)
            }}</small>
          </div>
        </div>
        <template v-if="jobs[k]">
          <div class="between wrap">
            <small
              >{{ jobs[k].Error && jobs[k].State === 'running' ? '等待重试' : stateNames[jobs[k].State] }} ·
              {{ jobs[k].Page }} / {{ jobs[k].Pages || '—' }} 页</small
            >
            <small>新增或修订 {{ jobs[k].Changed }} 期</small>
          </div>
          <progress :aria-label="g.name + '补档进度'" :value="jobs[k].Page" :max="jobs[k].Pages || 1" />
          <small class="error" v-if="jobs[k].Error"
            >{{ jobs[k].Error
            }}{{ jobs[k].State === 'running' ? ' · ' + stamp(jobs[k].Due) + ' 后重试' : '' }}</small
          >
        </template>
      </button>
      <p v-if="current?.error" class="error">{{ current.error }}</p>
      <small
        >{{ games[kind].name }} ·
        {{
          holes(current?.list || []).join('，') || '已载入区间内未发现明显断号'
        }}。跨年边界需对照公告。</small
      >
      <details>
        <summary>手动按页补档 · {{ games[kind].name }}</summary>
        <div class="stack">
          <div class="fields">
            <label>起始页<input type="number" v-model.number="page" min="1" max="500" /></label
            ><label>结束页<input type="number" v-model.number="end" min="1" max="500" /></label>
          </div>
          <button
            class="border"
            :disabled="running || app.syncing || page > end || end - page > 19 || page < 1 || end > 500"
            @click="sync(kind, page, end)"
          >
            {{ app.syncing ? app.syncMessage : '同步所选页' }}</button
          ><small
            >{{ running ? '请先暂停自动补档。' : '' }}每页 30 期，第 1 页为近期。每次最多 20
            页，重复资料自动合并。</small
          >
        </div>
      </details>
    </section>
    <section class="panel stack" v-if="app.account">
      <h2>个人资料备份</h2>
      <p>导出全部票据（含回收站）、实收、收藏和实验报告。导入按编号跳过已有记录，不覆盖当前内容。</p>
      <div class="row wrap">
        <button class="border" :disabled="restoring" @click="backup().catch(problem)">导出 JSON</button
        ><label class="link upload"
          >选择导入文件<input
            type="file"
            accept=".json"
            :disabled="restoring"
            @change="
              preview(($event.target as HTMLInputElement).files?.[0]);
              ($event.target as HTMLInputElement).value = '';
            "
        /></label>
      </div>
      <div class="strip" v-if="incoming">
        可导入 {{ importList.length }} 条 · 跳过 {{ duplicates }} 条
        <button class="link" :disabled="restoring || !importList.length" @click="restore">
          {{ restoring ? '导入中' : '确认导入' }}
        </button>
      </div>
    </section>
  </div>
</template>
<style scoped>
.backfill {
  padding: 16px;
  background: var(--mint);
  border-radius: 14px;
  gap: 10px;
}
.job {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 6px;
  width: 100%;
  text-align: left;
}
progress {
  width: 100%;
  height: 7px;
  accent-color: var(--teal);
}
summary {
  cursor: pointer;
  padding: 8px 0;
  color: var(--teal);
}
</style>
