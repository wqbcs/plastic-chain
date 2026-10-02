/**
 * skeleton.test.js - 骨架屏可见性切换测试
 */
import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import SkeletonLoader from '@/components/SkeletonLoader.vue'

describe('SkeletonLoader.vue - 骨架屏可见性切换', () => {
  it('✓ loading=true 时显示骨架、隐藏真实内容', () => {
    const wrapper = mount(SkeletonLoader, {
      props: { loading: true },
      slots: { default: '<div class="real">真实内容</div>' }
    })
    expect(wrapper.find('.skeleton-loader').exists()).toBe(true)
    expect(wrapper.find('.real').exists()).toBe(false)
  })

  it('✓ loading=false 时隐藏骨架、显示真实内容', () => {
    const wrapper = mount(SkeletonLoader, {
      props: { loading: false },
      slots: { default: '<div class="real">真实内容</div>' }
    })
    expect(wrapper.find('.skeleton-loader').exists()).toBe(false)
    expect(wrapper.find('.real').exists()).toBe(true)
  })

  it('✓ 切换 loading prop 可动态切换可见性', async () => {
    const wrapper = mount(SkeletonLoader, {
      props: { loading: true },
      slots: { default: '<div class="real">真实内容</div>' }
    })
    expect(wrapper.find('.real').exists()).toBe(false)
    await wrapper.setProps({ loading: false })
    expect(wrapper.find('.real').exists()).toBe(true)
  })
})
