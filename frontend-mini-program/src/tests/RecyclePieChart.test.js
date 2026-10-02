/**
 * RecyclePieChart 组件测试
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import RecyclePieChart from '@/components/charts/RecyclePieChart.vue'

vi.mock('echarts', () => ({
  init: vi.fn(() => ({
    setOption: vi.fn(),
    dispose: vi.fn(),
  })),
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
    expect(mockEcharts.init().dispose).toHaveBeenCalled()
  })

  it('handles empty data gracefully', () => {
    const wrapper = mount(RecyclePieChart, {
      props: { data: [] },
    })
    expect(wrapper.exists()).toBe(true)
  })
})
