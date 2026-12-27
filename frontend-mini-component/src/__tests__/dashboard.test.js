// 看板 store 单测：R10 重构为单接口聚合（/admin/dashboard 一次返回全部指标）
// 通过 vi.mock('@/api/admin') 拦截 getDashboard，断言 summary 映射正确
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import * as adminApi from '@/api/admin'
import { useDashboardStore } from '@/store/dashboard'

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

describe('useDashboardStore.load()', () => {
  it('单接口聚合：summary 从 getDashboard 响应正确映射全部指标', async () => {
    m.getDashboard.mockResolvedValue({
      pending_orders: 3,
      recent_orders: [{ id: 1 }],
      total_users: 10,
      total_recycled_kg: 120.5,
      total_carbon_kg: 45.2,
      active_points: 8800,
      today_orders: 7,
      points_circulated: 12345,
      recovery_points: [
        { id: 1, name: 'A', stock_kg: 30 },
        { id: 2, name: 'B', stock_kg: 12 },
      ],
      item_total: 20,
      order_total: 30,
    })

    const store = useDashboardStore()
    await store.load()

    expect(store.summary.pending_orders).toBe(3)
    expect(store.summary.user_total).toBe(10)
    expect(store.summary.item_total).toBe(20)
    expect(store.summary.order_total).toBe(30)
    expect(store.summary.recovery_total).toBe(8800) // active_points = 活跃回收点数（曾误标为「活跃积分」）
    expect(store.summary.total_recycled_kg).toBe(120.5)
    expect(store.summary.total_carbon_kg).toBe(45.2)
    expect(store.summary.today_orders).toBe(7)
    expect(store.summary.points_circulated).toBe(12345)
    expect(store.summary.recovery_points).toHaveLength(2)
    expect(store.summary.recent_orders).toHaveLength(1)
    expect(store.loading).toBe(false)
  })

  it('仅调用一次 getDashboard，不再并行多接口', async () => {
    m.getDashboard.mockResolvedValue({ pending_orders: 0, recent_orders: [] })

    const store = useDashboardStore()
    await store.load()

    expect(m.getDashboard).toHaveBeenCalledTimes(1)
    expect(m.listUsers).not.toHaveBeenCalled()
    expect(m.listExchangeItems).not.toHaveBeenCalled()
    expect(m.listOrders).not.toHaveBeenCalled()
    expect(m.listRecoveryPoints).not.toHaveBeenCalled()
  })

  it('getDashboard 失败时仍完成（容错），失败项记为 0 / 空数组', async () => {
    m.getDashboard.mockRejectedValue(new Error('timeout'))

    const store = useDashboardStore()
    await store.load()

    expect(store.summary.pending_orders).toBe(0)
    expect(store.summary.user_total).toBe(0)
    expect(store.summary.item_total).toBe(0)
    expect(store.summary.order_total).toBe(0)
    expect(store.summary.recovery_total).toBe(0)
    expect(store.summary.recent_orders).toEqual([])
    expect(store.summary.recovery_points).toEqual([])
    expect(store.loading).toBe(false)
  })

  it('缺失字段安全降级为 0 / 空数组（部分响应）', async () => {
    m.getDashboard.mockResolvedValue({ pending_orders: 2 }) // 仅部分字段

    const store = useDashboardStore()
    await store.load()

    expect(store.summary.pending_orders).toBe(2)
    expect(store.summary.user_total).toBe(0)
    expect(store.summary.total_recycled_kg).toBe(0)
    expect(store.summary.recovery_points).toEqual([])
    expect(store.loading).toBe(false)
  })
})
