import { defineStore } from 'pinia'
import * as adminApi from '@/api/admin'

// 看板聚合：单次调用 /admin/dashboard 即可拿到全部概览数据
// （后端 dashboard 已聚合用户/回收/碳/积分/订单等总量 + 回收点库存排名）

// 空摘要只有一个来源。此前 state 初始化、成功分支、失败回退是三份各自复制的字面量，
// 加一个字段时很容易只改成功分支，结果「接口成功时是对的、接口失败时少一个字段」——
// 页面在出错时反而更容易崩。现在三处都从这里取值，形状不可能漂移。
// 单测（__tests__/dashboard.test.js）会拿它和两个分支的实际 key 做对账。
export function emptySummary() {
  return {
    pending_orders: 0,
    user_total: 0,
    item_total: 0,
    recovery_total: 0,
    order_total: 0,
    total_recycled_kg: 0,
    // 北极星：本月循环塑料总重量（后端按调用时刻的自然月窗口算，并带上月份标签）。
    // 与 total_recycled_kg（历史累计）分开存：累计数只增不减，看不出这个月做得怎么样。
    month_recycled_kg: 0,
    month_label: '',
    // 近 12 个自然月的北极星走势（[{ month: "2026-12", kg: 42.5 }, ...]）。
    // 空月由后端补成 0 而不是省略：折线图跳过死月份会把「停了三个月」画成平滑增长。
    month_series: [],
    // 最早一条已核验记录所在的自然月（"2006-01"）。用来把序列里「尚未开始」的月份
    // 和「真的零回收」区分开：两者在折线上都是 0，含义却完全不同。
    series_started_month: '',
    // 被挡在业务口径之外的已核验演示/测试单量与重量。北极星只算真实订单，
    // 这两个字段负责解释「为什么数字比昨天小」——没有它们就是一句说不清的缩水。
    excluded_demo_orders: 0,
    excluded_demo_kg: 0,
    total_carbon_kg: 0,
    today_orders: 0,
    points_circulated: 0,
    recovery_points: [],
    recent_orders: [],
    // 回收订单的状态分布（核验漏斗）。null 表示「这项没取到」，{} 表示「一单都没有」——
    // 两者在看板上必须长得不一样，跟 month_series 的 0 有两种含义是同一个道理。
    order_status_counts: null,
    // 只算真实订单的状态分布 —— 漏斗真正的口径。与上面那个分开存，是因为
    // 「全量状态分布」仍有用途（一眼看清库里到底有多少单，含演示），
    // 但用它算通过率会把演示造数算成业务指标。
    // 注意：这里故意不拿 order_status_counts 兜底 —— 兜底就等于把演示数据又算回去。
    real_order_status_counts: null,
    // 订单来源构成 { REAL, DEMO, TEST }。看板据此写明「多少是演示数据」。
    order_source_counts: null,
  }
}

export const useDashboardStore = defineStore('dashboard', {
  state: () => ({
    summary: emptySummary(),
    loading: false,
    // 这次加载是否失败。失败时 summary 里那些 0 是占位值，页面必须据此明说「没取到」，
    // 否则运营看到的是一屏看起来正常的 0（假数据比空白更危险）。
    error: false,
  }),
  actions: {
    async load() {
      this.loading = true
      this.error = false
      try {
        const d = await adminApi.getDashboard()

        this.summary = {
          ...emptySummary(),
          pending_orders: d.pending_orders || 0,
          user_total: d.total_users || 0,
          item_total: d.item_total || 0,
          recovery_total: d.active_points || 0,
          order_total: d.order_total || 0,
          total_recycled_kg: d.total_recycled_kg || 0,
          month_recycled_kg: d.month_recycled_kg || 0,
          month_label: d.month_label || '',
          month_series: d.month_series || [],
          series_started_month: d.series_started_month || '',
          excluded_demo_orders: d.excluded_demo_orders || 0,
          excluded_demo_kg: d.excluded_demo_kg || 0,
          total_carbon_kg: d.total_carbon_kg || 0,
          today_orders: d.today_orders || 0,
          points_circulated: d.points_circulated || 0,
          recovery_points: d.recovery_points || [],
          recent_orders: d.recent_orders || [],
          // 后端取数失败时给 null，这里必须原样保留 null（不能 `|| {}` 抹成空对象，
          // 那会把「没取到」伪装成「一单都没有」）
          order_status_counts:
            d.order_status_counts && typeof d.order_status_counts === 'object' ? d.order_status_counts : null,
          // 与上面同一条规则：取不到就保留 null，绝不退回全量口径。
          real_order_status_counts:
            d.real_order_status_counts && typeof d.real_order_status_counts === 'object'
              ? d.real_order_status_counts
              : null,
          order_source_counts:
            d.order_source_counts && typeof d.order_source_counts === 'object'
              ? d.order_source_counts
              : null,
        }
      } catch (e) {
        // 容错：接口失败时回到空摘要，不让异常冒泡中断页面，
        // 但必须置 error，让看板页把「这些 0 不是真数」讲出来（见 DashboardView 顶部告警条）
        this.error = true
        this.summary = emptySummary()
      } finally {
        this.loading = false
      }
    },
  },
})
