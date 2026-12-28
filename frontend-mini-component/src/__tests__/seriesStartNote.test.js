// 「尚未开始」与「真的零回收」的注解判定。
//
// 这条逻辑之所以要测：序列里两种 0 在折线上完全一样，注解一旦判错，
// 运营会把还没上线的月份当成断档，或者反过来把真断档当成「还没开始」而不追。
import { describe, it, expect } from 'vitest'
import { buildSeriesStartNote } from '@/utils/seriesStartNote'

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
