import { describe, it, expect } from 'vitest'
import {
  planetOrbSize,
  planetOrbState,
  planetOrbStyle,
  PLANET_PALETTE,
} from '@/utils/planetVisual'

describe('planetVisual', () => {
  it('直径随阈值单调递增，且落在可见区间内', () => {
    const sizes = [10, 30, 50, 100, 200, 500, 1000, 2000].map((kg) => planetOrbSize(kg))
    for (let i = 1; i < sizes.length; i++) {
      expect(sizes[i]).toBeGreaterThanOrEqual(sizes[i - 1])
    }
    expect(sizes[0]).toBeGreaterThanOrEqual(34)
    expect(sizes[sizes.length - 1]).toBeLessThanOrEqual(64)
    // 最大的必须明显大于最小的，否则「跨 200 倍阈值」看不出来
    expect(sizes[sizes.length - 1] - sizes[0]).toBeGreaterThanOrEqual(20)
  })

  it('阈值非法时不返回 NaN', () => {
    expect(Number.isFinite(planetOrbSize(undefined))).toBe(true)
    expect(Number.isFinite(planetOrbSize(0))).toBe(true)
    expect(Number.isFinite(planetOrbSize('abc', 3))).toBe(true)
    expect(Number.isFinite(planetOrbSize(-5, 2))).toBe(true)
  })

  it('三态优先级：已解锁 > 下一颗 > 未解锁', () => {
    expect(planetOrbState({ code: 'MERCURY', is_unlocked: true }, 'MERCURY')).toBe('unlocked')
    expect(planetOrbState({ code: 'MERCURY', is_unlocked: false }, 'MERCURY')).toBe('next')
    expect(planetOrbState({ code: 'VENUS', is_unlocked: false }, 'MERCURY')).toBe('locked')
    expect(planetOrbState(null, 'MERCURY')).toBe('locked')
  })

  it('八颗星球各有各的颜色，没有复用', () => {
    const cores = Object.values(PLANET_PALETTE).map((p) => p.core)
    expect(new Set(cores).size).toBe(cores.length)
    expect(Object.keys(PLANET_PALETTE)).toHaveLength(8)
  })

  it('未知 code 退回中性灰，不返回 undefined', () => {
    const s = planetOrbStyle({ code: 'PLUTO', unlock_carbon_kg: 10, order: 9 })
    expect(s.core).toBeTruthy()
    expect(s.edge).toBeTruthy()
    expect(Number.isFinite(s.size)).toBe(true)
    expect(planetOrbStyle(null).size).toBe(34)
  })
})
