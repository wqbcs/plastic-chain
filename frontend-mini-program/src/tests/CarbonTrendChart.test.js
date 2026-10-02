/**
 * CarbonTrendChart 组件测试
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import CarbonTrendChart from '@/components/charts/CarbonTrendChart.vue'

vi.mock('echarts', () => ({
  init: vi.fn(() => ({
    setOption: vi.fn(),
    dispatchAction: vi.fn(),
    dispose: vi.fn(),
  })),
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
    expect(canvas.attributes('style')).toContain('400rpx')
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
    expect(mockEcharts.init().dispose).toHaveBeenCalled()
  })
})
