import {
  games,
  randomLine,
  lineText,
  seeded,
  hit,
  parseLine,
  gap,
  type Game,
  type Draw,
  type Line
} from './domain';
export type Config = { game: Game; mode: string; raw: string; seed: number; repeat: number };
export function experiment(cfg: Config, ds: Draw[]) {
  const { game, mode, raw, seed, repeat } = cfg,
    g = games[game];
  if (
    !Number.isInteger(repeat) ||
    repeat < 1 ||
    repeat > 1000 ||
    !Number.isInteger(seed) ||
    seed < 0 ||
    seed > 4294967295
  )
    throw Error('种子请填非负整数，对照组数为 1 至 1000');
  if (ds.length < 1 || ds.length > 500) throw Error('样本期数需为 1 至 500');
  const fixed = mode === '固定号码' ? parseLine(raw, game) : null;
  if (fixed && (fixed.Front.length !== g.n || fixed.Back.length !== g.b)) throw Error('请选择一组单式号码');
  const pick = seeded(seed + 91),
    random = seeded(seed);
  const buckets = () => Array(g.n + 1).fill(0) as number[];
  const control = Array.from({ length: repeat }, buckets),
    obs = buckets();
  const details: {
    issue: string;
    input: string;
    front: number;
    back: number;
    version: number;
    result: string;
    Level?: string;
    Rule?: string;
    Amount?: number;
  }[] = [];
  for (let i = 0; i < ds.length; i++) {
    const d = ds[i];
    let l: Line;
    if (fixed) l = fixed;
    else if (mode === '前 10 期频次') {
      if (!g.b) throw Error('按频次回放仅限分区型彩种');
      const sample = ds.slice(i + 1, i + 11);
      if (sample.length < 10 || sample.some((r, k) => gap(ds[i + k], r))) continue;
      const rank = (max: number, n: number, side: 'Front' | 'Back') => {
        const counts = Array(max + 1).fill(0);
        for (const s of sample) for (const v of s[side]) counts[v]++;
        return Array.from({ length: max }, (_, k) => k + 1)
          .sort((a, b) => counts[b] - counts[a] || a - b)
          .slice(0, n)
          .sort((a, b) => a - b);
      };
      l = {
        Mode: 'single',
        Front: rank(g.max, g.n, 'Front'),
        Back: rank(g.bm, g.b, 'Back'),
        Dan: [],
        BackDan: []
      };
    } else l = randomLine(game, pick);
    const [front, back] = hit(l, d);
    obs[front]++;
    details.push({
      issue: d.Issue,
      input: lineText(l),
      front,
      back,
      version: d.Rev,
      result: lineText({ ...d, Mode: 'single', Dan: [], BackDan: [] })
    });
    for (const b of control) b[hit(randomLine(game, random), d)[0]]++;
  }
  if (!details.length) throw Error('需要至少 11 期连续数据，前 10 期用于观察');
  const ranges = obs.map((_, i) => control.map((a) => a[i]).sort((a, b) => a - b));
  return {
    version: 1,
    cfg,
    observed: obs,
    mean: ranges.map((a) => +(a.reduce((s, n) => s + n, 0) / repeat).toFixed(2)),
    bounds: ranges.map((a) => [
      a[Math.floor(0.025 * repeat)],
      a[Math.min(repeat - 1, Math.floor(0.975 * repeat))]
    ]),
    details,
    samples: ds.map((d) => ({ Issue: d.Issue, Front: d.Front, Back: d.Back, Rev: d.Rev, Date: d.Date }))
  };
}
