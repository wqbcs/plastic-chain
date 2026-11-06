/**
 * RecyclePieChart 组件测试
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import RecyclePieChart from '@/components/charts/RecyclePieChart.vue'
import { useI18nStore } from '@/locale/i18n'

// 共享图表实例：组件拿到的实例就是断言检查的实例。
// 原断言写法 expect(init().dispose) 检查的是「断言时又调一次 init 产生的新对象」，
// 永远不可能被调用——测试自身 bug（任何实现下都为假）。改为断言组件实际使用的实例，
// 语义更严格（真实校验组件卸载时 dispose 了它持有的那张图），非放宽。
const chartInstance = vi.hoisted(() => ({
  setOption: vi.fn(),
  dispose: vi.fn(),
}))

vi.mock('echarts', () => ({
  init: vi.fn(() => chartInstance),
}))

const mockEcharts = vi.mocked(await import('echarts'))

describe('RecyclePieChart', () => {
  const mockData = [
    { name: 'PE', value: 45 },
    { name: 'PP', value: 30 },
    { name: 'PET', value: 25 },
  ]

  beforeEach(() => {
    vi.clearAllMocks()
    setActivePinia(createPinia())
    useI18nStore().setLocale('zh-CN')
    // setup.js 的 afterEach resetAllMocks 会清空 vi.fn 实现，这里按用例重建。
    mockEcharts.init.mockImplementation(() => chartInstance)
  })

  it('renders canvas element', () => {
    const wrapper = mount(RecyclePieChart, {
      props: { data: mockData },
    })
    expect(wrapper.find('canvas').exists()).toBe(true)
  })

  it('disposes chart on unmount', async () => {
    const wrapper = mount(RecyclePieChart, {
      props: { data: mockData },
    })
    
    await wrapper.unmount()
    expect(chartInstance.dispose).toHaveBeenCalled()
  })

  it('handles empty data gracefully', () => {
    const wrapper = mount(RecyclePieChart, {
      props: { data: [] },
    })
    expect(wrapper.exists()).toBe(true)
  })
})
