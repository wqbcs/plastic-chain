// 「尚未开始」与「真的零回收」的注解判定。
//
// 这条逻辑之所以要测：序列里两种 0 在折线上完全一样，注解一旦判错，
// 运营会把还没上线的月份当成断档，或者反过来把真断档当成「还没开始」而不追。
import { describe, it, expect } from 'vitest'
import { buildSeriesStartNote, splitSeriesAtStart } from '@/utils/seriesStartNote'

const series = [
  { month: '2026-01', kg: 0 },
  { month: '2026-02', kg: 0 },
  { month: '2026-03', kg: 1.5 },
]

describe('buildSeriesStartNote', () => {
  it('起点晚于第一个桶：给出「此前的 0 是尚未开始」的注解', () => {
    expect(buildSeriesStartNote('2026-03', series)).toBe(
      '折线从 2026-03 起才有已核验记录；此前的 0 表示「尚未开始」，不是零回收。'
    )
  })

  it('起点等于第一个桶：整窗都有业务，不显示注解（避免每张图都挂免责声明）', () => {
    expect(buildSeriesStartNote('2026-01', series)).toBe('')
  })

  it('起点早于窗口：不显示注解', () => {
    expect(buildSeriesStartNote('2025-06', series)).toBe('')
  })

  it('没有起点（后端没给 / 空串）：不显示注解', () => {
    expect(buildSeriesStartNote('', series)).toBe('')
    expect(buildSeriesStartNote(null, series)).toBe('')
    expect(buildSeriesStartNote(undefined, series)).toBe('')
  })

  it('起点不在窗口里：宁可不显示，也不标在找不到的刻度上', () => {
    expect(buildSeriesStartNote('2026-09', series)).toBe('')
  })

  it('空序列 / 脏数据不炸', () => {
    expect(buildSeriesStartNote('2026-03', [])).toBe('')
    expect(buildSeriesStartNote('2026-03', null)).toBe('')
    expect(buildSeriesStartNote('2026-03', [null, { kg: 1 }])).toBe('')
  })
})

// 图上分段：前段虚线（尚未开始）、正式段实线，两段在交界处断开。
// 之所以要测「断开」：若两段都连着画，前段的 0 会变成「从 0 平滑爬升」的假象 ——
// 那正好是这条需求要消除的误读，只是换了个形式。
describe('splitSeriesAtStart', () => {
  it('起点在序列中间：前段保留原值，交界之后为 null；正式段刚好相反', () => {
    const r = splitSeriesAtStart('2026-03', series)
    expect(r.cut).toBe(2)
    expect(r.before).toEqual([0, 0, null])
    expect(r.live).toEqual([null, null, 1.5])
  })

  it('两段在交界处不重叠也不留空洞：同一个下标只有一段有值', () => {
    const r = splitSeriesAtStart('2026-03', series)
    r.before.forEach((v, i) => {
      expect(v === null || r.live[i] === null).toBe(true)
    })
    // 起点那一桶属于正式段（那月真有记录）
    expect(r.live[2]).toBe(1.5)
  })

  it('起点就是第一桶：不分段（cut=-1，整段实线）', () => {
    const r = splitSeriesAtStart('2026-01', series)
    expect(r.cut).toBe(-1)
    expect(r.before).toEqual([])
    expect(r.live).toEqual([0, 0, 1.5])
  })

  it('起点早于窗口 / 不在窗口里 / 空值：都不分段，避免把线画丢', () => {
    for (const started of ['2025-06', '2026-09', '', null, undefined]) {
      const r = splitSeriesAtStart(started, series)
      expect(r.cut).toBe(-1)
      expect(r.live).toEqual([0, 0, 1.5])
    }
  })

  it('空序列 / 脏数据不炸：缺 kg 的桶按 0 处理', () => {
    expect(splitSeriesAtStart('2026-03', [])).toEqual({ cut: -1, before: [], live: [] })
    expect(splitSeriesAtStart('2026-03', null).live).toEqual([])
    const dirty = splitSeriesAtStart('2026-02', [{ month: '2026-01' }, { month: '2026-02', kg: 2 }])
    expect(dirty.before).toEqual([0, null])
    expect(dirty.live).toEqual([null, 2])
  })
})
