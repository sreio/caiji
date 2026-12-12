import { reactive, computed, markRaw } from 'vue';
import { games, type Draw, type Entry, type Saved, type Line, type Item, type Game } from './domain';
type Desktop = {
  Call: (method: string, data: string) => Promise<string>;
  Address: () => Promise<string>;
  Connect: (addr: string) => Promise<void>;
  Save: (name: string, text: string) => Promise<void>;
};
declare global {
  interface Window {
    go?: { main: { Desktop: Desktop } };
    runtime?: { BrowserOpenURL: (url: string) => void };
  }
}
export const desk = () => window.go?.main?.Desktop;
type Progress = {
  Game: Game;
  State: 'running' | 'paused' | 'failed' | 'done';
  Page: number;
  Pages: number;
  Changed: number;
  Due: number;
  Error: string;
  Attempts: number;
};
type History = {
  list: Draw[];
  last: number;
  error: string;
  cursor?: number;
  full?: boolean;
  campaigns?: { Start: string; End: string; Text: string }[];
};
export function promotion(d: Draw) {
  if (d.Game !== 'dlt') return '';
  const event = app.histories.dlt?.campaigns?.find((c) => d.Issue >= c.Start && d.Issue <= c.End);
  if (event) return event.Text;
  return d.Promotion || d.Prizes?.some((p) => p.Level.includes('派奖') && p.Cents > 0)
    ? '检测到历史派奖信息，请查阅当期公告。'
    : '';
}
export const id = () =>
  Array.from(crypto.getRandomValues(new Uint32Array(4)), (n) => n.toString(16).padStart(8, '0')).join('');
export const app = reactive({
  page: '开奖大厅',
  game: 'ssq' as Game,
  modal: '',
  editing: null as Entry | null,
  detail: null as Draw | null,
  checkIssue: '',
  draft: [] as Line[],
  pending: false,
  dirty: false,
  selected: '',
  filter: '全部记录',
  trial: '',
  info: '',
  toast: '',
  fail: false,
  online: false,
  ready: false,
  account: false,
  local: false,
  today: '',
  loading: false,
  syncing: false,
  syncMessage: '',
  histories: {} as Partial<Record<Game, History>>,
  backfill: [] as Progress[],
  supportsBackfill: false,
  items: [] as Item[],
  notes: [] as { content: string; at: number; seen: boolean }[],
  devices: [] as { id: number; me: boolean; name: string; at: number }[],
  address: '',
  afterLogin: '',
  hide: localStorage.getItem('hide') === '1'
});
export const history = computed(() => app.histories[app.game]);
export const draws = computed(() => history.value?.list.filter((d) => !d.Pending) ?? []);
export const game = computed(() => games[app.game]);
export const tickets = computed(() => app.items.filter((e): e is Entry => e.Kind === 'ticket'));
export const saved = computed(() => app.items.filter((e): e is Saved => e.Kind !== 'ticket'));
export const latest = (g: Game) => app.histories[g]?.list[0]?.Issue;
export const unseen = computed(() => app.notes.filter((n) => !n.seen).length);
let timer: number;
export function message(t: string, error = false) {
  app.toast = t;
  app.fail = error;
  clearTimeout(timer);
  timer = window.setTimeout(() => (app.toast = ''), error ? 6500 : 3000);
}
export function problem(err: unknown) {
  message(err instanceof Error ? err.message : String(err), true);
}
export function link(url: string) {
  if (!url.startsWith('https://')) return;
  if (window.runtime) window.runtime.BrowserOpenURL(url);
  else window.open(url, '_blank', 'noopener,noreferrer');
}
export async function api<T = any>(route: string, payload: unknown = {}): Promise<T> {
  const body = JSON.stringify(payload);
  let v;
  try {
    const native = desk();
    if (native) v = JSON.parse(await native.Call(route, body));
    else {
      const resp = await fetch('/api/' + route, {
        method: 'POST',
        body,
        headers: { 'Content-Type': 'application/json', 'X-Caiji': '1' },
        signal: AbortSignal.timeout(30000)
      });
      v = await resp.json();
    }
  } catch {
    throw Error('服务未连接，请检查地址和网络。当前输入仍保留在本页。');
  }
  if (v.error && !('list' in v)) throw Error(v.error);
  return v as T;
}
async function loadGame(g: Game, run: number) {
  const old = app.histories[g];
  const result = await api<History>('draws', { Game: g, Since: old?.cursor || 0 });
  if (run !== sequence) return;
  if (old && result.full === false) {
    if (!result.list.length) {
      old.last = result.last;
      old.error = result.error;
      old.cursor = result.cursor;
      return;
    }
    const updated = new Set(result.list.map((d) => d.Issue));
    result.list = result.list
      .concat(old.list.filter((d) => !updated.has(d.Issue)))
      .sort((a, b) => b.Issue.localeCompare(a.Issue));
  }
  result.list = markRaw(result.list);
  app.histories[g] = result;
}
let sequence = 0,
  pub = -1,
  priv = -1;
export async function refresh(force = false) {
  const run = ++sequence;
  try {
    const result = await api('status');
    if (run !== sequence) return;
    if (result.protocol !== 1) throw Error('请更新服务端或客户端');
    const old = app.account;
    app.account = result.account;
    app.ready = result.ready;
    app.local = result.local;
    app.today = result.today;
    app.supportsBackfill = Array.isArray(result.backfill);
    app.backfill = result.backfill || [];
    if (!app.account) {
      app.items = [];
      app.notes = [];
      app.devices = [];
      if (old) {
        app.selected = '';
        app.modal = '';
        app.dirty = false;
        app.editing = null;
        app.draft = [];
        app.trial = '';
        app.page = '开奖大厅';
      }
    }
    if (pub !== result.public) {
      const keys = Object.keys(games) as Game[];
      await Promise.all(keys.map((g) => loadGame(g, run)));
      if (run !== sequence) return;
      pub = result.public;
    }
    if (app.account && (force || !old || priv !== result.private)) {
      const data = await api('state');
      if (run !== sequence) return;
      if (
        old &&
        data.notes.length &&
        (app.notes[0]?.at !== data.notes[0].at || app.notes[0]?.content !== data.notes[0].content)
      ) {
        message('票夹中有新的核对结果');
        if (
          localStorage.getItem('notify') === '1' &&
          'Notification' in window &&
          Notification.permission === 'granted'
        ) {
          try {
            new Notification('彩记', { body: '有新结果，请查看票夹' });
          } catch {}
        }
      }
      app.items = data.items;
      app.notes = data.notes;
      app.devices = data.devices;
    }
    priv = result.private;
    app.online = true;
    app.info = '';
  } catch (err) {
    if (run === sequence) {
      app.online = false;
      app.info = String(err).replace('Error: ', '');
    }
  }
}
export function close() {
  if (app.pending || (app.dirty && !confirm('放弃本次未保存的输入？'))) return false;
  app.modal = '';
  app.dirty = false;
  app.afterLogin = '';
  return true;
}
export function navigate(page: string) {
  if (app.modal && !close()) return;
  app.page = page;
  window.scrollTo(0, 0);
}
export function requireAccount(target = '') {
  if (app.account) return true;
  app.afterLogin = target;
  app.modal = '登录';
  return false;
}
export function recorder(edit: Entry | null = null, lines: Line[] = [], issue = '') {
  app.editing = edit;
  app.draft = lines;
  app.checkIssue = issue;
  if (requireAccount('录入彩票')) app.modal = '录入彩票';
}
export function temporary(issue = '') {
  app.editing = null;
  app.draft = [];
  app.checkIssue = issue;
  app.modal = '号码核对';
}
export function view(d: Draw) {
  app.detail = d;
  app.modal = '开奖详情';
}
export function wallet(filter = '全部记录', entry = '') {
  app.selected = entry;
  app.filter = filter;
  navigate('我的票夹');
}
export async function update(item: Item, request = id(), remove = false) {
  await api('save', [
    { ID: item.ID, Kind: item.Kind, Body: item.Body, Version: item.Version, Request: request, Remove: remove }
  ]);
  await refresh();
}
export async function remember(kind: Saved['Kind'], body: Saved['Body']) {
  if (!requireAccount()) return;
  await update({ ID: id(), Kind: kind, Body: body, At: 0, Version: 0 });
  message(kind === 'favorite' ? '已加入收藏，未记账' : '已保存实验报告');
}
export async function sync(g: Game, first = 1, last = 1) {
  if (!requireAccount() || app.syncing) return;
  app.syncing = true;
  let total = 0;
  try {
    for (let i = first; i <= last; i++) {
      app.syncMessage = games[g].name + ' · 第 ' + i + ' 页';
      const v = await api('sync', { Game: g, Page: i });
      total += v.changed;
      if (i < last) await new Promise((ok) => setTimeout(ok, 1050));
    }
    message('同步完成，新增或修订 ' + total + ' 期');
  } catch (e) {
    problem(e);
  } finally {
    await refresh(true);
    app.syncing = false;
    app.syncMessage = '';
  }
}
