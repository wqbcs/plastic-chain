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
  CLEARANCE_STALE_DAYS,
  materialsOf,
  materialsLabel,
  acceptsMaterial,
  collectMaterials,
  clearanceOf,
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

describe('mapMarker - 接受材质（R14 FE-9）', () => {
  it('✓ 逗号串解析成大写编码数组，去重保序', () => {
    expect(materialsOf({ accepted_materials: 'PET,HDPE,PP' })).toEqual(['PET', 'HDPE', 'PP'])
    expect(materialsOf({ accepted_materials: 'pet, Pet ,HDPE' })).toEqual(['PET', 'HDPE'])
  })

  it('✓ 兼容中文逗号/分号/空格（管理端手填格式不稳时整行不消失）', () => {
    expect(materialsOf({ accepted_materials: 'PET，PP；HDPE ABS' })).toEqual(['PET', 'PP', 'HDPE', 'ABS'])
  })

  it('✓ 空串/缺省 = 未登记 → 空数组（不替点位承诺「什么都收」）', () => {
    expect(materialsOf({})).toEqual([])
    expect(materialsOf({ accepted_materials: '' })).toEqual([])
    expect(materialsOf({ accepted_materials: '   ' })).toEqual([])
    expect(materialsOf(null)).toEqual([])
  })

  it('✓ 三种以内全量展示，超过三种折叠为「等 N 种」', () => {
    expect(materialsLabel({ accepted_materials: 'PET,PP' })).toBe('PET · PP')
    expect(materialsLabel({ accepted_materials: 'PET,HDPE,PP' })).toBe('PET · HDPE · PP')
    expect(materialsLabel({ accepted_materials: 'PET,HDPE,PP,ABS,PVC' })).toBe('PET · HDPE · 等 5 种')
  })

  it('✓ 未登记时返回空串，页面据此整行不渲染', () => {
    expect(materialsLabel({})).toBe('')
    expect(materialsLabel(null)).toBe('')
  })
})

describe('mapMarker - 清运新鲜度（R14 FE-9）', () => {
  const NOW = Date.UTC(2026, 11, 26, 10, 0, 0)

  it('✓ 优先用后端现算的 cleared_days_ago', () => {
    expect(clearanceOf({ cleared_days_ago: 2 }, NOW)).toEqual({ days: 2, stale: false })
    expect(clearanceOf({ cleared_days_ago: 0 }, NOW)).toEqual({ days: 0, stale: false })
  })

  it('✓ 达到阈值升级为告警（阈值 3 天）', () => {
    expect(CLEARANCE_STALE_DAYS).toBe(3)
    expect(clearanceOf({ cleared_days_ago: 2 }, NOW).stale).toBe(false)
    expect(clearanceOf({ cleared_days_ago: 3 }, NOW).stale).toBe(true)
    expect(clearanceOf({ cleared_days_ago: 6 }, NOW).stale).toBe(true)
  })

  it('✓ 缺省时用 last_cleared_at 兜底，口径同样是整天向下取整', () => {
    const twoDaysAgo = new Date(NOW - 2 * 86400000 - 3600000).toISOString()
    expect(clearanceOf({ last_cleared_at: twoDaysAgo }, NOW).days).toBe(2)
  })

  it('✓ 负数（时钟漂移/脏数据）夹到 0，不出现「-1 天前」', () => {
    expect(clearanceOf({ cleared_days_ago: -1 }, NOW)).toEqual({ days: 0, stale: false })
  })

  it('✓ 从未清运/未登记 → null（不猜「刚清运」）', () => {
    expect(clearanceOf({ cleared_days_ago: null }, NOW)).toBeNull()
    expect(clearanceOf({}, NOW)).toBeNull()
    expect(clearanceOf({ last_cleared_at: 'not-a-date' }, NOW)).toBeNull()
    expect(clearanceOf(null, NOW)).toBeNull()
  })
})

describe('acceptsMaterial - 这个点收不收我手上这袋', () => {
  const pet = { accepted_materials: 'PET,HDPE,PP' }
  const ppOnly = { accepted_materials: 'PET,PP' }

  it('✓ 收就通过，不收就不通过（真实数据的材质组合）', () => {
    expect(acceptsMaterial(pet, 'HDPE')).toBe(true)
    expect(acceptsMaterial(ppOnly, 'HDPE')).toBe(false)
    expect(acceptsMaterial(pet, 'PP')).toBe(true)
    expect(acceptsMaterial(ppOnly, 'ABS')).toBe(false)
  })

  it('✓ 大小写与空白不影响判定（管理员手填 abs / ABS 是同一个料）', () => {
    expect(acceptsMaterial({ accepted_materials: 'hdpe' }, ' HDPE ')).toBe(true)
    expect(acceptsMaterial({ accepted_materials: ' hdpe , pp ' }, 'HDPE')).toBe(true)
  })

  it('✓ 空材质表示不筛，全部通过（筛选条「全部」靠这个）', () => {
    expect(acceptsMaterial(ppOnly, '')).toBe(true)
    expect(acceptsMaterial(ppOnly, null)).toBe(true)
  })

  it('✓ 未登记材质的点位不会被任何筛选命中（不替点位承诺）', () => {
    expect(acceptsMaterial({ accepted_materials: '' }, 'PET')).toBe(false)
    expect(acceptsMaterial({}, 'PET')).toBe(false)
  })
})

describe('collectMaterials - 筛选选项从数据里长出来', () => {
  it('✓ 合并去重并按字母序固定，刷新不跳序', () => {
    const points = [
      { accepted_materials: 'PET,HDPE,PP' },
      { accepted_materials: 'PET,PP' },
      { accepted_materials: 'PET,HDPE,PP,ABS' },
    ]
    expect(collectMaterials(points)).toEqual(['ABS', 'HDPE', 'PET', 'PP'])
  })

  it('✓ 不做大小写归一后重复出现（pet 与 PET 只出一个 PET）', () => {
    expect(collectMaterials([{ accepted_materials: 'pet' }, { accepted_materials: 'PET' }])).toEqual(['PET'])
  })

  it('✓ 没有材质登记 / 非数组输入 → 空数组（筛选条整条不渲染）', () => {
    expect(collectMaterials([{ accepted_materials: '' }, {}])).toEqual([])
    expect(collectMaterials(null)).toEqual([])
    expect(collectMaterials(undefined)).toEqual([])
  })
})
