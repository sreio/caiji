import { describe, it, expect } from 'vitest'
import {
  parseLine,
  countLines,
  lineText,
  issueList,
  periods,
  stats,
  randomLine,
  seeded,
  status,
  price,
  type Draw,
  type Entry
} from '../src/domain'
import { experiment } from '../src/experiment'

const sample = Array.from({ length: 33 }, (_, i) => ({
  Game: 'ssq',
  Date: '2026-04-01',
  Issue: String(2026060 - i),
  Rev: 1,
  Front: [1, 2, 3, 4, 5, 6 + (i % 20)],
  Back: [(i % 16) + 1]
})) as Draw[]
describe('号码输入', () => {
  it('跨年不补号并保持前导零和重号', () => {
    expect(issueList('25351,26001', 'pl5')).toEqual(['25351', '26001'])
    expect(lineText(parseLine('00102', 'pl5'))).toBe('00102')
    expect(parseLine('0 1 0', 'fc3d', 'group3').Front).toEqual([0, 1, 0])
    expect(() => parseLine('000', 'fc3d', 'group3')).toThrow()
    expect(() => issueList('26001 26001', 'pl3')).toThrow()
  })
  it('胆拖复原并按两个区组合计数', () => {
    const line = parseLine('01 02 # 03 04 05 06 07 + 01 # 02 03', 'dlt')
    expect(countLines([line], 'dlt')).toBe(20)
    expect(parseLine(lineText(line), 'dlt')).toEqual(line)
    expect(() => parseLine('01 01 02 03 04 05 + 09', 'ssq')).toThrow()
    expect(() => parseLine('01 02 03 04 05 06 + 17', 'ssq')).toThrow()
  })
  it('货币采用分，不截断多余小数', () => {
    expect(price('6.50')).toBe(650)
    expect(() => price('1.235')).toThrow()
  })
  it('条件不得冲突或自动放宽', () => {
    expect(() => randomLine('ssq', seeded(8), [1, 3], [1])).toThrow()
    const l = randomLine('ssq', seeded(8), [2, 4], [3])
    expect(l.Front).toEqual(expect.arrayContaining([2, 4]))
    expect(l.Front).not.toContain(3)
  })
})
describe('分析与实验', () => {
  it('缺期时按实际样本数统计且遗漏不穿过缺口', () => {
    const a = periods(
      sample.filter((_, i) => ![2, 3].includes(i)),
      30
    )
    expect(a.length).toBe(28)
    const r = stats(a, 'ssq', 0)
    expect(r[0].count).toBe(28)
    expect(r[9].missing).toBe(2)
    expect(r[9].lower).toBe(true)
  })
  it('位置型区分期数与总次数', () => {
    const ds = [{ Front: [0, 0, 0] }, { Front: [0, 1, 1] }].map((v, i) => ({ ...sample[i], ...v, Back: [] }))
    expect(stats(ds, 'pl3', 0)[0]).toMatchObject({ total: 4, count: 2 })
    expect(stats(ds, 'pl3', 3)[0]).toMatchObject({ total: 1, count: 1 })
  })
  it('固定快照可复跑，频次实验不使用当期或未来数据', () => {
    const cfg = { game: 'ssq' as const, mode: '前 10 期频次', raw: '', seed: 3811, repeat: 100 }
    const first = experiment(cfg, sample)
    expect(experiment(cfg, sample)).toEqual(first)
    expect(first.details).toHaveLength(23)
    expect(first.observed.reduce((a, b) => a + b, 0)).toBe(23)
    const other = sample.map((d, i) => (i < 5 ? { ...d, Front: [11, 15, 16, 17, 18, 19] } : d))
    expect(
      experiment(cfg, other)
        .details.slice(4)
        .map((r) => r.input)
    ).toEqual(first.details.slice(4).map((r) => r.input))
  })
  it('待核对与未中奖分别显示', () => {
    const entry = (results: unknown[]) => ({ Body: { Deleted: false }, Results: results }) as Entry
    expect(status(entry([{ Issue: '2026031', Draw: null }]), '2026030')).toBe('待开奖')
    expect(status(entry([{ Issue: '2026031', Draw: null }]), '2026032')).toBe('待核对')
    expect(status(entry([{ Issue: '2026031', Draw: sample[0], Reason: '无法确认' }]))).toBe('待复核')
    expect(status(entry([{ Issue: '2026031', Draw: sample[0] }]))).toBe('未中奖')
  })
})
