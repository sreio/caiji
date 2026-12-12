<script setup lang="ts">
import { ref, onMounted, watch, computed, nextTick } from 'vue';
import {
  House,
  Tickets,
  DataAnalysis,
  DataBoard,
  MagicStick,
  Setting,
  Bell,
  Plus,
  Close,
  MoreFilled,
  User,
  CircleCheckFilled,
  Refresh,
  ArrowRight
} from '@element-plus/icons-vue';
import {
  app,
  api,
  promotion,
  refresh,
  navigate,
  close,
  recorder,
  temporary,
  requireAccount,
  desk,
  unseen,
  problem,
  link,
  message,
  draws,
  view
} from './app';
import { games, stamp, money } from './domain';
import Home from './Home.vue';
import Wallet from './Wallet.vue';
import Analysis from './Analysis.vue';
import Research from './Research.vue';
import Tools from './Tools.vue';
import Settings from './Settings.vue';
import RecordForm from './RecordForm.vue';
import Balls from './Balls.vue';
const menu = [
  ['开奖大厅', House, Home, '开奖'],
  ['我的票夹', Tickets, Wallet, '票夹'],
  ['数据分析', DataAnalysis, Analysis, '分析'],
  ['历史实验', DataBoard, Research, '实验'],
  ['号码工具', MagicStick, Tools, '工具'],
  ['设置', Setting, Settings, '设置']
] as const;
const screen = computed(() => menu.find((v) => v[0] === app.page)?.[2] || Home);
const modal = ref<HTMLDialogElement>(),
  pass = ref(''),
  confirmPass = ref(''),
  error = ref(''),
  busy = ref(false);
const detail = computed(() => app.detail);
const index = computed(() => draws.value.findIndex((d) => d.Issue === app.detail?.Issue));
function openWeb() {
  if (!window.runtime) return message('无法启动浏览器，请在设置中查看同步服务地址。', true);
  // 使用客户端已校验的服务根地址，不携带票夹登录信息。
  window.runtime.BrowserOpenURL(app.address);
}
async function revisions() {
  const d = detail.value;
  versions.value = [];
  if (app.modal !== '开奖详情' || !d || !app.account) return;
  try {
    const result = await api('versions', { Game: d.Game, Issue: d.Issue });
    if (d === detail.value) versions.value = result;
  } catch (e) {
    problem(e);
  }
}
const versions = ref<{ at: number; version: number; body: NonNullable<typeof app.detail> }[]>([]);
async function login() {
  if (!app.ready && pass.value !== confirmPass.value) {
    error.value = '两次密码不一致';
    return;
  }
  busy.value = true;
  try {
    await api(app.ready ? 'login' : 'setup', {
      Password: pass.value,
      Device: desk() ? '桌面客户端' : innerWidth < 768 ? '手机浏览器' : '桌面浏览器'
    });
    pass.value = confirmPass.value = '';
    await refresh(true);
    if (!app.account) throw Error('暂时无法确认登录状态，请重新连接');
    app.modal = app.afterLogin;
    app.afterLogin = '';
    message('已连接私人票夹');
  } catch (e) {
    error.value = (e as Error).message;
  } finally {
    busy.value = false;
  }
}
async function notices() {
  if (!requireAccount('消息中心')) return;
  app.modal = '消息中心';
  await api('seen');
  await refresh(true);
}
watch(
  () => app.modal,
  async (v) => {
    error.value = '';
    pass.value = confirmPass.value = '';
    await nextTick();
    if (!v) {
      modal.value?.close();
      return;
    }
    if (!modal.value?.open) modal.value?.showModal();
    modal.value?.scrollTo(0, 0);
    if (v === '开奖详情') await revisions();
  }
);
watch(detail, (_, old) => {
  if (old && app.modal === '开奖详情' && modal.value?.open) {
    modal.value.scrollTo(0, 0);
    void revisions();
  }
});
onMounted(async () => {
  app.loading = true;
  if (desk()) app.address = await desk()!.Address();
  await refresh(true);
  app.loading = false;
  setInterval(() => {
    if (!document.hidden && !app.pending && !app.syncing) void refresh();
  }, 5000);
  document.addEventListener('visibilitychange', () => {
    if (!document.hidden) void refresh();
  });
  window.addEventListener('online', () => refresh(true));
  window.addEventListener('beforeunload', (e) => {
    if (app.dirty) {
      e.preventDefault();
      e.returnValue = true;
    }
  });
});
</script>
<template>
  <div class="shell">
    <aside>
      <button class="brand" @click="navigate('开奖大厅')"><img src="/mark.svg" alt="" />彩记</button>
      <nav>
        <button
          v-for="m in menu.slice(0, 5)"
          :key="m[0]"
          :class="{ active: app.page === m[0] }"
          @click="navigate(m[0])"
        >
          <component :is="m[1]" />{{ m[0] }}
        </button>
      </nav>
      <div class="sidefoot">
        <button :class="{ active: app.page === '设置' }" @click="navigate('设置')"><Setting />设置</button>
        <button class="connection" @click="app.account ? navigate('设置') : requireAccount()">
          <CircleCheckFilled v-if="app.account && app.online" /><User v-else />{{
            !app.online ? '未连接' : app.account ? '已同步' : app.ready ? '登录票夹' : '初始化账户'
          }}
        </button>
      </div>
    </aside>
    <main>
      <header class="top">
        <div class="row">
          <img class="mobile-logo" src="/mark.svg" alt="" />
          <h1>{{ app.page }}</h1>
          <span v-if="!app.online && !app.loading" class="badge warn">离线</span>
        </div>
        <div class="row">
          <button
            v-if="desk() && app.address"
            class="icon"
            aria-label="打开网页版"
            :title="'在浏览器中打开彩记 · ' + app.address"
            @click="openWeb"
          >
            <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6">
              <circle cx="12" cy="12" r="9.25" />
              <ellipse cx="12" cy="12" rx="4.2" ry="9.25" />
              <path d="M2.75 12h18.5" />
            </svg>
          </button>
          <button class="icon" aria-label="消息中心" @click="notices().catch(problem)">
            <Bell /><i v-if="unseen" class="dot"></i>
          </button>
          <button v-if="['开奖大厅', '我的票夹'].includes(app.page)" class="primary" @click="recorder()">
            <Plus />录入彩票
          </button>
          <button v-else-if="!app.account" class="border" @click="requireAccount()">
            {{ app.ready ? '登录' : '初始化' }}
          </button>
        </div>
      </header>
      <div v-if="app.info" class="error strip">
        {{ app.info }} <button @click="refresh(true)"><Refresh />重连</button
        ><button @click="navigate('设置')">设置</button>
      </div>
      <div v-if="app.loading" class="empty">正在载入档案…</div>
      <component v-else :is="screen" />
    </main>
    <div class="bottom">
      <button
        v-for="m in menu.slice(0, 3)"
        :key="m[0]"
        :class="{ active: app.page === m[0] }"
        @click="navigate(m[0])"
      >
        <component :is="m[1]" />{{ m[3] }}</button
      ><button :class="{ active: menu.slice(3).some((m) => m[0] === app.page) }" @click="app.modal = '更多'">
        <MoreFilled />更多
      </button>
    </div>
  </div>
  <dialog
    ref="modal"
    aria-labelledby="dialog-title"
    :class="{ small: ['登录', '更多', '消息中心'].includes(app.modal) }"
    @cancel.prevent="close()"
    @click.self="close()"
  >
    <section>
      <header class="panel-head">
        <h2 id="dialog-title">
          {{ app.modal === '登录' ? (app.ready ? '登录我的票夹' : '初始化私人账户') : app.modal }}
        </h2>
        <button class="icon" aria-label="关闭" @click="close()"><Close /></button>
      </header>
      <div class="dialog-body">
        <form v-if="app.modal === '登录'" class="stack" @submit.prevent="login">
          <p>
            {{
              app.ready
                ? '输入此服务的个人密码。不同设备连接同一地址即可共享票夹。'
                : '为这台服务设置唯一的个人密码。请妥善保存，其他设备也使用这个密码。'
            }}
          </p>
          <p class="error" v-if="!app.online">请连接彩记服务后再登录。</p>
          <p class="error" v-else-if="!app.ready && !app.local">
            请先在服务器本机以默认地址运行，完成账户初始化。
          </p>
          <template v-else>
            <label
              >密码<input
                type="password"
                v-model="pass"
                :autocomplete="app.ready ? 'current-password' : 'new-password'"
                required
                minlength="10"
                placeholder="至少 10 位"
            /></label>
            <label v-if="!app.ready"
              >确认密码<input type="password" v-model="confirmPass" autocomplete="new-password" required
            /></label>
            <p v-if="error" class="error">{{ error }}</p>
            <button class="primary" :disabled="busy">
              {{ app.ready ? '登录' : '创建私人账户' }}
            </button></template
          >
        </form>
        <div v-if="app.modal === '更多'" class="stack">
          <button v-for="m in menu.slice(3)" :key="m[0]" class="bar" @click="navigate(m[0])">
            <component :is="m[1]" />{{ m[0] }}<ArrowRight class="right" />
          </button>
        </div>
        <div v-if="app.modal === '消息中心'">
          <p class="empty" v-if="!app.notes.length">暂无通知。已录入票据有新开奖或更正时，会在这里提醒。</p>
          <button
            v-for="n in app.notes"
            :key="n.at + n.content"
            class="list-item"
            @click="navigate('我的票夹')"
          >
            {{ n.content }}<small>{{ stamp(n.at) }}</small>
          </button>
        </div>
        <RecordForm v-if="['录入彩票', '号码核对'].includes(app.modal)" />
        <div v-if="app.modal === '开奖详情' && detail" class="stack">
          <div class="between wrap">
            <h3>{{ games[detail.Game].name }} · 第 {{ detail.Issue }} 期</h3>
            <div class="row">
              <button
                class="link"
                :disabled="index < 0 || index >= draws.length - 1"
                @click="view(draws[index + 1])"
              >
                上期</button
              ><button class="link" :disabled="index <= 0" @click="view(draws[index - 1])">下期</button>
            </div>
          </div>
          <Balls class="medium" :row="detail" />
          <div class="between">
            <span>{{ detail.Date }} · 公告版本 {{ detail.Rev }}</span
            ><button class="link" @click="link(detail.URL)">官方来源 ↗</button>
          </div>
          <div class="strip" v-if="promotion(detail)">
            <b>大乐透派奖期</b> · {{ promotion(detail) }}
            <p>以下为当期奖表。核对时请填写完整纸票，追加奖金与活动派奖分别计算。</p>
          </div>
          <div class="strip" v-if="detail.Game === 'ssq' && detail.Issue >= '2026014'">
            福运奖{{ detail.Special === 'yes' ? ' · 已见官方奖表' : '适用状态待确认，单中三个红球时须复核' }}
          </div>
          <div v-if="detail.Sales || detail.Pool" class="metrics">
            <div>
              销售额<b>{{
                detail.Sales ? Number(detail.Sales.replaceAll(',', '')).toLocaleString() + ' 元' : '—'
              }}</b>
            </div>
            <div>
              奖池<b>{{
                detail.Pool ? Number(detail.Pool.replaceAll(',', '')).toLocaleString() + ' 元' : '—'
              }}</b>
            </div>
          </div>
          <table v-if="detail.Prizes?.length">
            <thead>
              <tr>
                <th>奖级</th>
                <th>注数</th>
                <th>单注金额</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="p in detail.Prizes" :key="p.Level">
                <td>{{ p.Level }}</td>
                <td>{{ p.Count || '—' }}</td>
                <td>{{ money(p.Cents) }}</td>
              </tr>
            </tbody>
          </table>
          <p v-else>未提供奖级金额，详见当期公告。</p>
          <p v-if="detail.Area">{{ detail.Area }}</p>
          <details v-if="versions.length > 1">
            <summary>历次修订</summary>
            <div v-for="v in versions" :key="v.version">
              <small>第 {{ v.version }} 版 · {{ stamp(v.at) }}</small
              ><Balls :row="v.body" />
            </div>
          </details>
          <div class="row">
            <button
              class="primary"
              @click="
                app.game = detail.Game;
                temporary(detail.Issue);
              "
            >
              核对号码</button
            ><button
              class="border"
              @click="
                app.game = detail.Game;
                recorder(null, [], detail.Issue);
              "
            >
              补录此期
            </button>
          </div>
        </div>
      </div>
    </section>
    <div class="toast" v-if="app.toast && app.modal" :class="{ bad: app.fail }" role="status">
      {{ app.toast }}
    </div>
  </dialog>
  <div v-if="app.toast && !app.modal" class="toast" :class="{ bad: app.fail }" role="status">
    {{ app.toast }}
  </div>
</template>
