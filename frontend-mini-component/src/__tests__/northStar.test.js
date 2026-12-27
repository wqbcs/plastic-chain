// 北极星展示格式化 + 看板映射的守门测试。
// 单独一个文件是因为它守的是「数字怎么被人看见」：kg 数被格式化成 0 还是「—」，
// 直接决定运营看到的是「这个月真的没有回收」还是「接口挂了」。
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import * as adminApi from '@/api/admin'
import { useDashboardStore } from '@/store/dashboard'
import { fmtKg } from '@/utils/format'

vi.mock('@/api/admin', () => ({
  getDashboard: vi.fn(),
  listUsers: vi.fn(),
  listExchangeItems: vi.fn(),
  listOrders: vi.fn(),
  listRecoveryPoints: vi.fn(),
}))

const m = vi.mocked(adminApi)

beforeEach(() => {
  setActivePinia(createPinia())
  vi.clearAllMocks()
})

describe('fmtKg', () => {
  it('整数不带小数，非整数保留两位', () => {
    expect(fmtKg(0)).toBe('0')
    expect(fmtKg(7)).toBe('7')
    expect(fmtKg(7.5)).toBe('7.50')
    expect(fmtKg(12.345)).toBe('12.35')
  })

  it('千位以上加分隔符，方便一眼读数', () => {
    expect(fmtKg(1000)).toBe('1,000')
    expect(fmtKg(1234567)).toBe('1,234,567')
    expect(fmtKg(1234.5)).toBe('1,234.50')
  })

  it('取不到值时不显示 0，而显示「—」', () => {
    expect(fmtKg(undefined)).toBe('—')
    expect(fmtKg(null)).toBe('—')
    expect(fmtKg(Number.NaN)).toBe('—')
  })
})

describe('看板 store：北极星字段', () => {
  it('month_recycled_kg / month_label 正确映射', async () => {
    m.getDashboard.mockResolvedValue({
      month_recycled_kg: 42.75,
      month_label: '2026-12',
      total_recycled_kg: 120.5,
    })

    const store = useDashboardStore()
    await store.load()

    expect(store.summary.month_recycled_kg).toBe(42.75)
    expect(store.summary.month_label).toBe('2026-12')
    // 累计量与月度量是两个口径，不能互相顶替
    expect(store.summary.total_recycled_kg).toBe(120.5)
  })

  it('老后端没有这两个字段时安全降级为 0 / 空串', async () => {
    m.getDashboard.mockResolvedValue({ total_recycled_kg: 9 })

    const store = useDashboardStore()
    await store.load()

    expect(store.summary.month_recycled_kg).toBe(0)
    expect(store.summary.month_label).toBe('')
  })

  it('接口失败时月度字段回到 0 且 error=true（页面据此显示「—」）', async () => {
    m.getDashboard.mockRejectedValue(new Error('timeout'))

    const store = useDashboardStore()
    await store.load()

    expect(store.error).toBe(true)
    expect(store.summary.month_recycled_kg).toBe(0)
    expect(store.summary.month_label).toBe('')
  })

  it('recovery_total 承接的是 active_points（活跃回收点数），不是积分', async () => {
    m.getDashboard.mockResolvedValue({ active_points: 12, points_circulated: 3456 })

    const store = useDashboardStore()
    await store.load()

    expect(store.summary.recovery_total).toBe(12)
    expect(store.summary.points_circulated).toBe(3456)
  })

  it('month_series 原样保留，缺字段时降级为空数组', async () => {
    m.getDashboard.mockResolvedValue({
      month_series: [
        { month: '2026-11', kg: 12.5 },
        { month: '2026-12', kg: 42.75 },
      ],
    })

    const store = useDashboardStore()
    await store.load()

    expect(store.summary.month_series).toHaveLength(2)
    expect(store.summary.month_series[1]).toEqual({ month: '2026-12', kg: 42.75 })

    m.getDashboard.mockResolvedValue({})
    await store.load()
    expect(store.summary.month_series).toEqual([])
  })
})
