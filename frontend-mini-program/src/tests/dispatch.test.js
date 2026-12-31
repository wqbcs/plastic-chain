/**
 * R12 FE-4 智能派单 —— C 端候选工具单测（Vitest，零网络 mock，纯函数）。
 * 跟随 src/tests/*.test.js 范式：仅断言纯逻辑，不触网、不依赖 DOM。
 */
import { describe, it, expect } from 'vitest'
import {
  pickTopCandidates,
  formatDistanceMeters,
  formatRemainingKg,
  hasAvailableCandidates,
  pickNearestAvailable,
} from '../utils/dispatch'

describe('dispatch utils - pickTopCandidates', () => {
  const cands = [
    { point_id: 1, name: '近点A', distance_m: 120, remaining_kg: 90 },
    { point_id: 2, name: '远点B', distance_m: 540, remaining_kg: 80 },
    { point_id: 3, name: '中点C', distance_m: 300, remaining_kg: 70 },
    { point_id: 4, name: '远点D', distance_m: 900, remaining_kg: 60 },
  ]

  it('✓ returns at most n candidates (default 3)', () => {
    const top = pickTopCandidates(cands)
    expect(top).toHaveLength(3)
    expect(top[0].point_id).toBe(1)
  })

  it('✓ respects explicit n', () => {
    expect(pickTopCandidates(cands, 2)).toHaveLength(2)
    expect(pickTopCandidates(cands, 10)).toHaveLength(4)
  })

  it('✓ safe on empty / non-array input', () => {
    expect(pickTopCandidates([])).toEqual([])
    expect(pickTopCandidates(null)).toEqual([])
    expect(pickTopCandidates(undefined)).toEqual([])
  })
})

describe('dispatch utils - formatDistanceMeters', () => {
  it('✓ shows meters below 1000', () => {
    expect(formatDistanceMeters(120)).toBe('120 m')
    expect(formatDistanceMeters(0)).toBe('0 m')
  })
  it('✓ shows km at or above 1000', () => {
    expect(formatDistanceMeters(1200)).toBe('1.2 km')
    expect(formatDistanceMeters(540)).toBe('540 m')
  })
  it('✓ tolerates non-numeric input', () => {
    expect(formatDistanceMeters(undefined)).toBe('0 m')
    expect(formatDistanceMeters('abc')).toBe('0 m')
  })
})

describe('dispatch utils - formatRemainingKg', () => {
  it('✓ formats one decimal', () => {
    expect(formatRemainingKg(90)).toBe('90.0 kg')
    expect(formatRemainingKg(7.5)).toBe('7.5 kg')
  })
  it('✓ tolerates non-numeric input', () => {
    expect(formatRemainingKg(undefined)).toBe('0.0 kg')
    expect(formatRemainingKg('abc')).toBe('0.0 kg')
  })
})

describe('dispatch utils - hasAvailableCandidates', () => {
  it('✓ true when candidates exist', () => {
    expect(hasAvailableCandidates([{ point_id: 1 }])).toBe(true)
  })
  it('✓ false when empty / missing', () => {
    expect(hasAvailableCandidates([])).toBe(false)
    expect(hasAvailableCandidates(null)).toBe(false)
  })
})

describe('dispatch utils - pickNearestAvailable', () => {
  const point = (over) => ({
    id: 1,
    status: 'ACTIVE',
    current_stock_kg: 10,
    capacity_per_day_kg: 80,
    distance_m: 100,
    ...over,
  })

  it('✓ 按距离取最近的一个', () => {
    const got = pickNearestAvailable([point({ id: 1, distance_m: 900 }), point({ id: 2, distance_m: 120 })])
    expect(got.id).toBe(2)
  })

  it('✓ 跳过停用点与当日容量已满的点（与后端派单口径一致）', () => {
    const got = pickNearestAvailable([
      point({ id: 1, distance_m: 50, status: 'INACTIVE' }),
      point({ id: 2, distance_m: 80, current_stock_kg: 80 }),
      point({ id: 3, distance_m: 500 }),
    ])
    expect(got.id).toBe(3)
  })

  it('✓ 没有距离的点排在最后，不当成 0 米「就在脚下」', () => {
    const got = pickNearestAvailable([
      point({ id: 1, distance_m: null }),
      point({ id: 2, distance_m: 2000 }),
    ])
    expect(got.id).toBe(2)
  })

  it('✓ 距离相同则剩余容量大的优先', () => {
    const got = pickNearestAvailable([
      point({ id: 1, current_stock_kg: 70 }),
      point({ id: 2, current_stock_kg: 5 }),
    ])
    expect(got.id).toBe(2)
  })

  it('✓ 全部不可用时返回 null（交给调用方如实降级，不硬凑一个点）', () => {
    expect(pickNearestAvailable([point({ status: 'INACTIVE' }), point({ id: 2, current_stock_kg: 96 })])).toBeNull()
    expect(pickNearestAvailable([])).toBeNull()
    expect(pickNearestAvailable(null)).toBeNull()
  })
})
