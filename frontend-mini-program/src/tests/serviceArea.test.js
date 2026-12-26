import { describe, expect, it } from 'vitest'
import {
  COVERAGE,
  SERVICE_AREA,
  WALK,
  ringBounds,
  serviceRingsOf,
  walkMinutes,
  withinWalkWindow,
} from '@/utils/serviceArea'

describe('serviceArea / 服务圈口径', () => {
  it('口径来自千舆实测，不是随手写的常数', () => {
    expect(SERVICE_AREA.provider).toBe('高德千舆')
    expect(SERVICE_AREA.windowMinutes).toBe(15)
    // 三圈面积合计 3.89 km²；单圈数值也要留档，便于和文档对账。
    expect(SERVICE_AREA.measuredKm2.total).toBeCloseTo(3.89, 2)
    expect(SERVICE_AREA.measuredKm2.lgp + SERVICE_AREA.measuredKm2.pjp + SERVICE_AREA.measuredKm2.westStation).toBeCloseTo(
      3.88,
      2
    )
    // 绕行系数来自 A↔B 步行 4.36 km / 直线 3.2 km。
    expect(WALK.detourFactor).toBeCloseTo(4.36 / 3.2, 3)
    expect(COVERAGE.blindPct + COVERAGE.coveredPct).toBeCloseTo(100, 1)
  })
})

describe('serviceArea / serviceRingsOf', () => {
  it('只给测算过半径的点位画圈', () => {
    const rings = serviceRingsOf([
      { id: 1, lat: 36.054778, lng: 103.777496, service_radius_m: 602 },
      { id: 2, lat: 36.056462, lng: 103.742257, service_radius_m: null },
      { id: 3, lat: 36.068819, lng: 103.752106 },
      { id: 4, lat: 36.1, lng: 103.8, service_radius_m: 0 },
    ])
    expect(rings).toHaveLength(1)
    expect(rings[0]).toEqual({ id: 1, lat: 36.054778, lng: 103.777496, radius: 602 })
  })

  it('坐标非法的点位一律跳过，避免画出跑到赤道上的圈', () => {
    const rings = serviceRingsOf([
      { id: 1, lat: 0, lng: 0, service_radius_m: 600 },
      { id: 2, lat: 'x', lng: 103.7, service_radius_m: 600 },
      { id: 3, service_radius_m: 600 },
    ])
    expect(rings).toEqual([])
  })

  it('入参不是数组时返回空数组，不抛错', () => {
    expect(serviceRingsOf(null)).toEqual([])
    expect(serviceRingsOf(undefined)).toEqual([])
    expect(serviceRingsOf({})).toEqual([])
  })
})

describe('serviceArea / walkMinutes', () => {
  it('按绕行系数与常速换算：0.8 km 直线 ≈ 14 分钟', () => {
    // 800 × 1.3625 / 80 = 13.625 → 14
    expect(walkMinutes(800)).toBe(14)
  })

  it('已知两点校验：3200 m 直线（千舆实测步行 4.36 km / 58 分）', () => {
    // 3200 × 1.3625 / 80 = 54.5 → 55，与千舆实测 58 分钟差 3 分钟，
    // 这个偏差就是「估算」二字的来源，界面上必须写「约」。
    expect(walkMinutes(3200)).toBe(55)
    expect(Math.abs(walkMinutes(3200) - 58)).toBeLessThanOrEqual(5)
  })

  it('拿不到距离就返回 null，绝不返回 0（0 分钟=就在脚下，是假信息）', () => {
    expect(walkMinutes(null)).toBeNull()
    expect(walkMinutes(undefined)).toBeNull()
    expect(walkMinutes(0)).toBeNull()
    expect(walkMinutes(-5)).toBeNull()
    expect(walkMinutes('abc')).toBeNull()
  })

  it('极近的距离进 1 分钟，不出现「约 0 分钟」', () => {
    expect(walkMinutes(30)).toBe(1)
  })
})

describe('serviceArea / withinWalkWindow', () => {
  it('15 分钟窗口对应直线约 0.88 km', () => {
    expect(withinWalkWindow(880)).toBe(true)
    expect(withinWalkWindow(900)).toBe(false)
  })

  it('没有距离不算可达', () => {
    expect(withinWalkWindow(null)).toBe(false)
  })
})

describe('serviceArea / ringBounds（不能用 L.circle().getBounds()）', () => {
  it('602 米圈得到约 ±0.0054° 的纬度盒，经度盒因纬度修正略宽', () => {
    const [[s, w], [n, e]] = ringBounds({ lat: 36.054778, lng: 103.777496, radius: 602 })
    expect(n - s).toBeCloseTo((602 / 111320) * 2, 6)
    // 兰州纬度 36°，cos≈0.809，所以同样的米数对应更大的经度跨度
    expect(e - w).toBeGreaterThan(n - s)
    expect(e - w).toBeCloseTo((602 / (111320 * Math.cos((36.054778 * Math.PI) / 180))) * 2, 6)
    expect(s).toBeLessThan(36.054778)
    expect(n).toBeGreaterThan(36.054778)
    expect(w).toBeLessThan(103.777496)
    expect(e).toBeGreaterThan(103.777496)
  })

  it('半径或坐标非法时返回 null，交给调用方跳过', () => {
    expect(ringBounds({ lat: 36, lng: 103, radius: 0 })).toBeNull()
    expect(ringBounds({ lat: 36, lng: 103, radius: null })).toBeNull()
    expect(ringBounds({ lat: NaN, lng: 103, radius: 600 })).toBeNull()
    expect(ringBounds(null)).toBeNull()
  })

  it('极点附近不会除出 Infinity', () => {
    const box = ringBounds({ lat: 90, lng: 0, radius: 600 })
    expect(Number.isFinite(box[0][1])).toBe(true)
    expect(Number.isFinite(box[1][1])).toBe(true)
  })
})
