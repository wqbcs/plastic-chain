/**
 * mapMarker 纯函数单测：回收点「能不能交投」的派生规则、距离文案与排序。
 *
 * 重点是几条「宁可少说也不能说错」的规则：
 *   - 距离未知 → 「—」，不能是 0 m；
 *   - 关着的点位不能因为更近就排第一；
 *   - 可用性不能只靠颜色（markerModifier 返回的是状态而非颜色）。
 */
import { describe, it, expect } from 'vitest'
import {
  AVAILABILITY,
  availabilityOf,
  markerModifier,
  formatDistance,
  sortPoints,
  boundsOf,
  amapMarkerUrl,
  stockLabel,
} from '@/utils/mapMarker'

const activePoint = (over = {}) => ({
  id: 1,
  name: 'A',
  lat: 36.054778,
  lng: 103.777496,
  status: 'ACTIVE',
  current_stock_kg: 10,
  capacity_per_day_kg: 100,
  distance_m: 320,
  ...over,
})

describe('availabilityOf', () => {
  it('ACTIVE 且库存低于日处理能力 → open', () => {
    expect(availabilityOf(activePoint())).toBe(AVAILABILITY.OPEN)
  })

  it('库存达到日处理能力 → full（今天清不完，别让用户白跑）', () => {
    expect(availabilityOf(activePoint({ current_stock_kg: 100 }))).toBe(AVAILABILITY.FULL)
    expect(availabilityOf(activePoint({ current_stock_kg: 150 }))).toBe(AVAILABILITY.FULL)
  })

  it('非 ACTIVE → closed', () => {
    expect(availabilityOf(activePoint({ status: 'INACTIVE' }))).toBe(AVAILABILITY.CLOSED)
    expect(availabilityOf(activePoint({ status: 'MAINTENANCE' }))).toBe(AVAILABILITY.CLOSED)
  })

  it('空点位不崩，按 closed 处理', () => {
    expect(availabilityOf(null)).toBe(AVAILABILITY.CLOSED)
    expect(availabilityOf(undefined)).toBe(AVAILABILITY.CLOSED)
  })

  it('capacity 缺失/为 0 时不做「已积压」判断（没有依据就不下结论）', () => {
    expect(availabilityOf(activePoint({ capacity_per_day_kg: 0, current_stock_kg: 999 }))).toBe(
      AVAILABILITY.OPEN
    )
  })
})

describe('markerModifier', () => {
  it('返回状态修饰类而不是颜色值——形状/图标由样式层决定', () => {
    expect(markerModifier(activePoint())).toBe('is-open')
    expect(markerModifier(activePoint({ status: 'INACTIVE' }))).toBe('is-closed')
    expect(markerModifier(activePoint({ current_stock_kg: 200 }))).toBe('is-full')
  })
})

describe('formatDistance', () => {
  it('小于 1 公里按米取整', () => {
    expect(formatDistance(320)).toBe('320 m')
    expect(formatDistance(0)).toBe('0 m')
    expect(formatDistance(999.4)).toBe('999 m')
  })

  it('大于等于 1 公里按公里保留一位', () => {
    expect(formatDistance(1000)).toBe('1.0 km')
    expect(formatDistance(3170)).toBe('3.2 km')
  })

  it('未知距离给「—」，绝不给 0', () => {
    expect(formatDistance(null)).toBe('—')
    expect(formatDistance(undefined)).toBe('—')
    expect(formatDistance(NaN)).toBe('—')
    expect(formatDistance('abc')).toBe('—')
    expect(formatDistance(-1)).toBe('—')
  })
})

describe('sortPoints', () => {
  it('可交投优先于更近的停用点位', () => {
    const list = [
      activePoint({ id: 1, status: 'INACTIVE', distance_m: 10 }),
      activePoint({ id: 2, distance_m: 900 }),
    ]
    expect(sortPoints(list).map((p) => p.id)).toEqual([2, 1])
  })

  it('同为可交投时按距离升序', () => {
    const list = [
      activePoint({ id: 1, distance_m: 900 }),
      activePoint({ id: 2, distance_m: 100 }),
    ]
    expect(sortPoints(list).map((p) => p.id)).toEqual([2, 1])
  })

  it('已积压排在可交投之后、停用之前', () => {
    const list = [
      activePoint({ id: 1, status: 'INACTIVE', distance_m: 10 }),
      activePoint({ id: 2, current_stock_kg: 500, distance_m: 20 }),
      activePoint({ id: 3, distance_m: 5000 }),
    ]
    expect(sortPoints(list).map((p) => p.id)).toEqual([3, 2, 1])
  })

  it('无距离的点不因 null 被当成 0 而排到最前', () => {
    const list = [
      activePoint({ id: 1, distance_m: null }),
      activePoint({ id: 2, distance_m: 400 }),
    ]
    expect(sortPoints(list).map((p) => p.id)).toEqual([2, 1])
  })

  it('不修改入参（纯函数）', () => {
    const list = [activePoint({ id: 1, distance_m: 900 }), activePoint({ id: 2, distance_m: 100 })]
    const snapshot = list.map((p) => p.id)
    sortPoints(list)
    expect(list.map((p) => p.id)).toEqual(snapshot)
  })

  it('非数组输入安全返回空数组', () => {
    expect(sortPoints(null)).toEqual([])
    expect(sortPoints(undefined)).toEqual([])
  })
})

describe('boundsOf', () => {
  it('单点也给出最小跨度，避免 fitBounds 缩到街区级', () => {
    const b = boundsOf([activePoint()], null)
    expect(b[1][0] - b[0][0]).toBeCloseTo(0.005, 5)
    expect(b[1][1] - b[0][1]).toBeCloseTo(0.005, 5)
  })

  it('多点覆盖全部坐标', () => {
    const b = boundsOf(
      [activePoint({ lat: 36.05, lng: 103.74 }), activePoint({ lat: 36.07, lng: 103.78 })],
      null
    )
    expect(b[0][0]).toBeLessThanOrEqual(36.05)
    expect(b[1][0]).toBeGreaterThanOrEqual(36.07)
    expect(b[0][1]).toBeLessThanOrEqual(103.74)
    expect(b[1][1]).toBeGreaterThanOrEqual(103.78)
  })

  it('把定位点算进视野', () => {
    const b = boundsOf([activePoint({ lat: 36.05, lng: 103.77 })], { lat: 36.2, lng: 103.9 })
    expect(b[1][0]).toBeGreaterThanOrEqual(36.2)
  })

  it('空点位且无定位 → null（调用方回退到默认城市中心）', () => {
    expect(boundsOf([], null)).toBeNull()
    expect(boundsOf(null, { lat: 0, lng: 0 })).toBeNull()
  })

  it('(0,0) 占位不参与视野计算', () => {
    const b = boundsOf([activePoint({ lat: 0, lng: 0 })], null)
    expect(b).toBeNull()
  })
})

describe('amapMarkerUrl', () => {
  it('按 经度,纬度 顺序拼高德 URI', () => {
    const url = amapMarkerUrl(activePoint())
    expect(url).toContain('position=103.777496,36.054778')
    expect(url).toContain('coordinate=gaode')
  })

  it('坐标非法或 (0,0) 占位时返回空串（不生成坏链接）', () => {
    expect(amapMarkerUrl({ lat: 0, lng: 0 })).toBe('')
    expect(amapMarkerUrl({ lat: NaN, lng: 1 })).toBe('')
  })
})

describe('mapMarker - stockLabel（PRD 4.2 库存摘要）', () => {
  it('✓ 现存 / 日处理能力，原值口径', () => {
    expect(stockLabel({ current_stock_kg: 86, capacity_per_day_kg: 100 })).toBe('86/100 kg')
    expect(stockLabel({ current_stock_kg: 12, capacity_per_day_kg: 120 })).toBe('12/120 kg')
  })

  it('✓ 四舍五入到整数公斤（小数字段不该显示 0.0001 kg 这种尾数）', () => {
    expect(stockLabel({ current_stock_kg: 11.6, capacity_per_day_kg: 120 })).toBe('12/120 kg')
  })

  it('✓ 容量缺失或为 0 时返回空串，不显示「0/0 kg」', () => {
    expect(stockLabel({ current_stock_kg: 10, capacity_per_day_kg: 0 })).toBe('')
    expect(stockLabel({ current_stock_kg: 10 })).toBe('')
    expect(stockLabel(null)).toBe('')
  })

  it('✓ 负数库存按 0 显示（数据异常时不显示 -3/100 kg 吓人）', () => {
    expect(stockLabel({ current_stock_kg: -3, capacity_per_day_kg: 100 })).toBe('0/100 kg')
  })
})
