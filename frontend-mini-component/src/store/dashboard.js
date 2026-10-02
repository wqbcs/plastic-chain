import { defineStore } from 'pinia'
import * as adminApi from '@/api/admin'

// 看板聚合：单次调用 /admin/dashboard 即可拿到全部概览数据
// （后端 dashboard 已聚合用户/回收/碳/积分/订单等总量 + 回收点库存排名）
export const useDashboardStore = defineStore('dashboard', {
  state: () => ({
    summary: {
      pending_orders: 0,
      user_total: 0,
      item_total: 0,
      recovery_total: 0,
      order_total: 0,
      total_recycled_kg: 0,
      total_carbon_kg: 0,
      today_orders: 0,
      points_circulated: 0,
      recovery_points: [],
      recent_orders: [],
    },
    loading: false,
  }),
  actions: {
    async load() {
      this.loading = true
      try {
        const d = await adminApi.getDashboard()

        this.summary = {
          pending_orders: d.pending_orders || 0,
          user_total: d.total_users || 0,
          item_total: d.item_total || 0,
          recovery_total: d.active_points || 0,
          order_total: d.order_total || 0,
          total_recycled_kg: d.total_recycled_kg || 0,
          total_carbon_kg: d.total_carbon_kg || 0,
          today_orders: d.today_orders || 0,
          points_circulated: d.points_circulated || 0,
          recovery_points: d.recovery_points || [],
          recent_orders: d.recent_orders || [],
        }
      } catch (e) {
        // 容错：接口失败时保持初始默认值（0 / 空数组），不让异常冒泡中断页面
        this.summary = {
          pending_orders: 0,
          user_total: 0,
          item_total: 0,
          recovery_total: 0,
          order_total: 0,
          total_recycled_kg: 0,
          total_carbon_kg: 0,
          today_orders: 0,
          points_circulated: 0,
          recovery_points: [],
          recent_orders: [],
        }
      } finally {
        this.loading = false
      }
    },
  },
})
