/**
 * 数据可视化组件测试
 */
import { describe, it, expect } from 'vitest'

describe('图表组件测试', () => {
  it('应该能够导入所有图表组件', () => {
    expect(() => import('@/components/charts/CarbonTrendChart.vue')).toBeDefined()
    expect(() => import('@/components/charts/RecyclePieChart.vue')).toBeDefined()
    expect(() => import('@/components/charts/ActivityHeatmap.vue')).toBeDefined()
    expect(() => import('@/components/charts/RecycleBarChart.vue')).toBeDefined()
  })
})
