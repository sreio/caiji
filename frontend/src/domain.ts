export const games = {
  ssq: { name: '双色球', n: 6, max: 33, b: 1, bm: 16, unit: '红球', other: '蓝球', digits: 7 },
  dlt: { name: '大乐透', n: 5, max: 35, b: 2, bm: 12, unit: '前区', other: '后区', digits: 5 },
  fc3d: { name: '福彩3D', n: 3, max: 9, b: 0, bm: 0, unit: '数字', other: '', digits: 7 },
  pl3: { name: '排列3', n: 3, max: 9, b: 0, bm: 0, unit: '数字', other: '', digits: 5 },
  pl5: { name: '排列5', n: 5, max: 9, b: 0, bm: 0, unit: '数字', other: '', digits: 5 }
};
export type Game = keyof typeof games;
export type Line = { Mode: string; Front: number[]; Back: number[]; Dan: number[]; BackDan: number[] };
export type Draw = {
  Game: Game;
  Issue: string;
  Date: string;
  URL: string;
  Area: string;
  Pool: string;
  Sales: string;
  Front: number[];
  Back: number[];
  Rev: number;
  Special: string;
  Promotion: boolean;
  Prizes: { Level: string; Count: string; Cents: number }[] | null;
  Pending?: Draw;
};
export type Ticket = {
  PrintedRate?: number;
  Game: Game;
  Issues: string[];
  Lines: Line[];
  Date: string;
  Cost: number;
  Multiple: number;
  Extra: boolean;
  Deleted: boolean;
  Note: string;
  Receipts: { Date: string; Amount: number }[];
};
export type Outcome = {
  Bonus: number;
  BonusNote: string;
  Issue: string;
  Draw: Draw | null;
  Reason: string;
  Won: boolean;
  Cents: number;
  Rule: string;
  Partial: boolean;
  Lines:
    | {
        Count: number;
        Front: number;
        Back: number;
        Reason: string;
        Hits: { Level: string; Cents: number; Count: number; Bonus: number }[] | null;
      }[]
    | null;
};
export type Entry = {
  ID: string;
  Kind: 'ticket';
  Version: number;
  At: number;
  Body: Ticket;
  Results: Outcome[] | null;
};
export type Saved = {
  ID: string;
  Kind: 'favorite' | 'report';
  Version: number;
  At: number;
  Body: { Game: Game; Title: string; Lines?: Line[]; Text?: string };
};
export type Item = Entry | Saved;
export const pad = (n: number) => String(n).padStart(2, '0');
export const money = (n: number) =>
  n < 0
    ? '待确认'
    : '¥' + (n / 100).toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
export const stamp = (ts: number) =>
  ts ? new Date(ts * 1000).toLocaleString('zh-CN', { hour12: false }) : '未同步';
export function price(s: string) {
  if (!/^\d{1,11}(\.\d{1,2})?$/.test(s)) throw Error('金额请填写到分，最多两位小数');
  return Math.round(Number(s) * 100);
}
export function textNumbers(raw: string, digital = false): number[] {
  if (!raw.trim()) return [];
  if (!/^[\d\s,，、]+$/.test(raw)) throw Error('请用空格或逗号分隔号码');
  return (digital ? raw.replace(/[\s,，、]/g, '').split('') : raw.trim().split(/[\s,，、]+/)).map(Number);
}
function zone(raw: string, n: number, max: number) {
  const parts = raw.split(/[#＃]/);
  if (parts.length > 2) throw Error('每区只允许一个 # 分隔胆码与拖码');
  const dan = parts.length === 2 ? textNumbers(parts[0]) : [];
  const all = [...dan, ...textNumbers(parts.at(-1)!)].sort((a, b) => a - b);
  if (all.length < n || all.some((x) => x < 1 || x > max) || new Set(all).size !== all.length)
    throw Error('此区需至少 ' + n + ' 个 01–' + max + ' 的不重复号码');
  if (parts.length === 2 && (!dan.length || dan.length >= n || all.length === n))
    throw Error('请检查胆码数量和拖码数量');
  return { all, dan };
}
export function parseLine(raw: string, game: Game, mode = 'single'): Line {
  const g = games[game];
  if (!g.b) {
    const f = textNumbers(raw, true);
    if (f.length !== g.n) throw Error('需要 ' + g.n + ' 位数字，可含 0 和重复号码');
    if (mode !== 'single' && (g.n !== 3 || new Set(f).size !== (mode === 'group3' ? 2 : 3)))
      throw Error('组选 3 要求两同号，组选 6 要求三个不同号');
    return { Mode: mode, Front: f, Back: [], Dan: [], BackDan: [] };
  }
  let parts = raw.split(/[+＋|]/);
  if (parts.length === 1) {
    const nums = textNumbers(raw);
    if (nums.length !== g.n + g.b) throw Error('复式或胆拖请用 + 分隔两区');
    parts = [nums.slice(0, g.n).join(' '), nums.slice(g.n).join(' ')];
  }
  if (parts.length !== 2) throw Error('请用一个 + 分区');
  const f = zone(parts[0], g.n, g.max),
    b = zone(parts[1], g.b, g.bm);
  return { Mode: 'single', Front: f.all, Back: b.all, Dan: f.dan, BackDan: b.dan };
}
export function lineText(l: Line) {
  function format(a: number[], d: number[] = []) {
    if (!d?.length) return a.map(pad).join(' ');
    return (
      d.map(pad).join(' ') +
      ' # ' +
      a
        .filter((v) => !d.includes(v))
        .map(pad)
        .join(' ')
    );
  }
  return l.Back?.length ? format(l.Front, l.Dan) + ' + ' + format(l.Back, l.BackDan) : l.Front.join('');
}
function choose(n: number, k: number) {
  let v = 1;
  for (let i = 1; i <= k; i++) v = (v * (n - i + 1)) / i;
  return v;
}
export function countLines(lines: Line[], game: Game) {
  const g = games[game];
  return lines.reduce(
    (sum, l) =>
      sum +
      (g.b
        ? choose(l.Front.length - l.Dan.length, g.n - l.Dan.length) *
          choose(l.Back.length - l.BackDan.length, g.b - l.BackDan.length)
        : 1),
    0
  );
}
export function issueList(raw: string, game: Game) {
  const a = raw.trim().split(/[\s,，、]+/);
  if (
    !raw.trim() ||
    a.length > 100 ||
    new Set(a).size !== a.length ||
    a.some(
      (v) => v.length !== games[game].digits || !/^\d+$/.test(v) || +v.slice(-3) < 1 || +v.slice(-3) > 366
    )
  )
    throw Error('请填写不重复的 ' + games[game].digits + ' 位完整期号');
  return a;
}
export const received = (t: Ticket) => t.Receipts.reduce((sum, r) => sum + r.Amount, 0);
export function status(e: Entry, latest?: string) {
  const a = e.Results ?? [];
  if (e.Body.Deleted) return '回收站';
  if (a.some((x) => x.Reason && x.Draw)) return '待复核';
  if (!a.length || a.some((x) => !x.Draw))
    return latest && a.every((x) => x.Draw || x.Issue > latest) ? '待开奖' : '待核对';
  return a.some((x) => x.Won) ? '已命中' : '未中奖';
}
export const gap = (a: Draw, b: Draw) =>
  a.Date.slice(0, 4) === b.Date.slice(0, 4)
    ? +a.Issue - +b.Issue !== 1
    : !a.Issue.endsWith('001') || +a.Date.slice(0, 4) !== +b.Date.slice(0, 4) + 1;
export function periods(ds: Draw[], limit: number) {
  if (!ds.length || limit === 0) return ds;
  let total = 1,
    i = 1;
  for (; i < ds.length; i++) {
    const delta = +ds[i - 1].Issue - +ds[i].Issue;
    total += ds[i].Date.slice(0, 4) === ds[i - 1].Date.slice(0, 4) ? delta : 1;
    if (total > limit) break;
  }
  return ds.slice(0, i);
}
export function holes(ds: Draw[]) {
  const list: string[] = [];
  ds.slice(1).forEach((d, i) => {
    if (gap(ds[i], d)) list.push(d.Issue + ' — ' + ds[i].Issue);
  });
  return list;
}
export function stats(ds: Draw[], game: Game, area: number) {
  const g = games[game];
  const nums = (d: Draw) =>
    g.b ? (area === 0 ? d.Front : d.Back) : area === 0 ? d.Front : [d.Front[area - 1]];
  return Array.from({ length: g.b ? (area === 0 ? g.max : g.bm) : 10 }, (_, i) => {
    const num = g.b ? i + 1 : i,
      marks = ds.map((d) => nums(d).filter((x) => x === num).length);
    const intervals: number[] = [];
    let missing = 0,
      lower = true,
      prior = -1;
    for (let k = 0; k < ds.length; k++) {
      if (k && gap(ds[k - 1], ds[k])) prior = -1;
      if (marks[k]) {
        if (prior >= 0) intervals.push(k - prior - 1);
        prior = k;
      }
    }
    for (let k = 0; k < ds.length; k++) {
      if (k && gap(ds[k - 1], ds[k])) break;
      if (marks[k]) {
        lower = false;
        break;
      }
      missing++;
    }
    return {
      num,
      marks,
      missing,
      lower,
      count: marks.filter(Boolean).length,
      total: marks.reduce((a, b) => a + b, 0),
      avg: intervals.length ? (intervals.reduce((a, b) => a + b) / intervals.length).toFixed(1) : '—'
    };
  });
}
export function seeded(seed: number) {
  let s = seed >>> 0;
  return () => {
    s = (Math.imul(s, 1664525) + 1013904223) >>> 0;
    return s / 4294967296;
  };
}
export function randomLine(
  game: Game,
  rng: () => number,
  include: number[] = [],
  exclude: number[] = []
): Line {
  const g = games[game];
  function pick(n: number, max: number, fixed: number[], skip: number[]) {
    const pool = Array.from({ length: max }, (_, i) => i + 1).filter(
      (x) => !fixed.includes(x) && !skip.includes(x)
    );
    if (
      fixed.length > n ||
      fixed.some((x) => skip.includes(x)) ||
      [...fixed, ...skip].some((x) => x < 1 || x > max) ||
      new Set(fixed).size !== fixed.length ||
      pool.length + fixed.length < n
    )
      throw Error('锁定、排除或范围冲突，请调整条件');
    const a = fixed.slice();
    while (a.length < n) a.push(pool.splice(Math.floor(rng() * pool.length), 1)[0]);
    return a.sort((a, b) => a - b);
  }
  return {
    Mode: 'single',
    Front: g.b
      ? pick(g.n, g.max, include, exclude)
      : Array.from({ length: g.n }, () => Math.floor(rng() * 10)),
    Back: pick(g.b, g.bm, [], []),
    Dan: [],
    BackDan: []
  };
}
export function hit(l: Line, d: Draw) {
  const front = l.Front.filter((x, i) => (d.Back?.length ? d.Front.includes(x) : d.Front[i] === x)).length;
  return [front, l.Back.filter((x) => d.Back?.includes(x)).length];
}
