// 看板 store 单测：R10 重构为单接口聚合（/admin/dashboard 一次返回全部指标）
// 通过 vi.mock('@/api/admin') 拦截 getDashboard，断言 summary 映射正确
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import * as adminApi from '@/api/admin'
import { useDashboardStore, emptySummary } from '@/store/dashboard'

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

// 起点月份是新增字段，同时它也是「空月 vs 未开始」这件事的唯一依据。
describe('series_started_month（区分「尚未开始」与「真的零回收」）', () => {
  it('成功分支要把 series_started_month 原样带进 summary', async () => {
    m.getDashboard.mockResolvedValue({
      month_series: [
        { month: '2026-01', kg: 0 },
        { month: '2026-02', kg: 0 },
      ],
      series_started_month: '2026-02',
    })

    const store = useDashboardStore()
    await store.load()

    expect(store.summary.series_started_month).toBe('2026-02')
  })

  it('接口不给这个字段时降级为空串（前端据此不显示注解）', async () => {
    m.getDashboard.mockResolvedValue({ month_series: [] })

    const store = useDashboardStore()
    await store.load()

    expect(store.summary.series_started_month).toBe('')
  })
})

// 这条守的是「加字段只改成功分支」这类漂移：三处 summary 必须是同一个形状。
describe('summary 形状一致性', () => {
  it('成功分支的 key 集合等于 emptySummary 的 key 集合', async () => {
    m.getDashboard.mockResolvedValue({ pending_orders: 1 })

    const store = useDashboardStore()
    await store.load()

    expect(Object.keys(store.summary).sort()).toEqual(Object.keys(emptySummary()).sort())
  })

  it('失败回退的 key 集合也等于 emptySummary 的 key 集合', async () => {
    m.getDashboard.mockRejectedValue(new Error('boom'))

    const store = useDashboardStore()
    await store.load()

    expect(Object.keys(store.summary).sort()).toEqual(Object.keys(emptySummary()).sort())
    expect(store.error).toBe(true)
  })

  // 口径守卫：漏斗必须只认 real_order_status_counts。
  // 早前后端只给全量分布，29 单演示数据（其中 11 单超时）被算进漏斗，
  // 于是「超时率」看起来像个流程问题，实际是没有人去扫演示码。
  it('real_order_status_counts 缺失时保持 null，不回落到全量口径', async () => {
    m.getDashboard.mockResolvedValue({
      order_status_counts: { VERIFIED: 10, EXPIRED: 5 },
    })

    const store = useDashboardStore()
    await store.load()

    expect(store.summary.order_status_counts).toEqual({ VERIFIED: 10, EXPIRED: 5 })
    expect(store.summary.real_order_status_counts).toBeNull()
    expect(store.summary.order_source_counts).toBeNull()
  })

  it('后端给出真实口径与来源构成时原样透传', async () => {
    m.getDashboard.mockResolvedValue({
      real_order_status_counts: { VERIFIED: 17, EXPIRED: 7, REJECTED: 3, PENDING_VERIFY: 2 },
      order_source_counts: { REAL: 29, DEMO: 29 },
    })

    const store = useDashboardStore()
    await store.load()

    expect(store.summary.real_order_status_counts).toEqual({
      VERIFIED: 17,
      EXPIRED: 7,
      REJECTED: 3,
      PENDING_VERIFY: 2,
    })
    expect(store.summary.order_source_counts).toEqual({ REAL: 29, DEMO: 29 })
  })
})
