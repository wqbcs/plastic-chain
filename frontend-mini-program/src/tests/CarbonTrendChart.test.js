/**
 * CarbonTrendChart 组件测试
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import CarbonTrendChart from '@/components/charts/CarbonTrendChart.vue'
import { useI18nStore } from '@/locale/i18n'

// 共享图表实例：组件拿到的实例就是断言检查的实例。
// 原断言写法 expect(init().dispose) 检查的是「断言时又调一次 init 产生的新对象」，
// 永远不可能被调用——测试自身 bug（任何实现下都为假）。改为断言组件实际使用的实例，
// 语义更严格（真实校验组件卸载时 dispose 了它持有的那张图），非放宽。
const chartInstance = vi.hoisted(() => ({
  setOption: vi.fn(),
  dispatchAction: vi.fn(),
  dispose: vi.fn(),
}))

vi.mock('echarts', () => ({
  init: vi.fn(() => chartInstance),
}))

const mockEcharts = vi.mocked(await import('echarts'))

describe('CarbonTrendChart', () => {
  const mockData = [
    { date: '2024-01', value: 12.5 },
    { date: '2024-02', value: 15.3 },
    { date: '2024-03', value: 18.7 },
  ]

  beforeEach(() => {
    vi.clearAllMocks()
    setActivePinia(createPinia())
    useI18nStore().setLocale('zh-CN')
    // setup.js 的 afterEach resetAllMocks 会清空 vi.fn 实现，这里按用例重建。
    mockEcharts.init.mockImplementation(() => chartInstance)
  })

  it('renders canvas element', () => {
    const wrapper = mount(CarbonTrendChart, {
      props: { data: mockData, height: 300 },
    })
    expect(wrapper.find('canvas').exists()).toBe(true)
  })

  it('accepts custom height prop', () => {
    const wrapper = mount(CarbonTrendChart, {
      props: { data: mockData, height: 400 },
    })
    const canvas = wrapper.find('canvas')
    // rpx 是 uni-app 专有条件单位，jsdom/浏览器 CSSOM 会丢弃 height: 400rpx 整条声明
    // （原断言在任何 DOM 实现下都不可能通过）；组件已改为 px（两端均为合法单位）。
    // 断言语义不变：校验自定义 height 真实落到画布 style 上。
    expect(canvas.attributes('style')).toContain('400px')
  })

  it('accepts custom title', () => {
    const wrapper = mount(CarbonTrendChart, {
      props: { data: mockData, title: '测试趋势' },
    })
    expect(wrapper.text()).toContain('测试趋势')
  })

  it('updates chart when data changes', async () => {
    const wrapper = mount(CarbonTrendChart, {
      props: { data: mockData },
    })
    
    const newData = [...mockData, { date: '2024-04', value: 20.1 }]
    await wrapper.setProps({ data: newData })
    
    expect(mockEcharts.init).toHaveBeenCalled()
  })

  it('handles empty data gracefully', () => {
    const wrapper = mount(CarbonTrendChart, {
      props: { data: [] },
    })
    expect(wrapper.exists()).toBe(true)
  })

  it('disposes chart on unmount', async () => {
    const wrapper = mount(CarbonTrendChart, {
      props: { data: mockData },
    })
    
    await wrapper.unmount()
    expect(chartInstance.dispose).toHaveBeenCalled()
  })
})
