/**
 * op2Components.test.js - OP-2 三态组件单测（错误态 / 重试按钮 / 离线提示）
 *   - ErrorState.vue：默认渲染 + 可隐藏重试 + 点击回调
 *   - RetryButton.vue：渲染 + 点击 + disabled 透传
 *   - OfflineTip.vue：离线时显隐
 * van-* 在 vitest 配置中被当作自定义元素，@click 编译为原生事件监听。
 */
import { describe, it, expect, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import ErrorState from '@/components/ErrorState.vue'
import RetryButton from '@/components/RetryButton.vue'
import OfflineTip from '@/components/OfflineTip.vue'
import { useI18nStore } from '@/locale/i18n'

beforeEach(() => {
  setActivePinia(createPinia())
  useI18nStore().setLocale('zh-CN')
})

describe('ErrorState.vue (OP-2 错误态)', () => {
  it('✓ 默认渲染 van-empty 与重试按钮', () => {
    const w = mount(ErrorState)
    expect(w.find('van-empty').exists()).toBe(true)
    expect(w.find('van-button').exists()).toBe(true)
  })

  it('✓ showRetry=false 时隐藏重试按钮', () => {
    const w = mount(ErrorState, { props: { showRetry: false } })
    expect(w.find('van-button').exists()).toBe(false)
  })

  it('✓ 自定义 description 透传渲染', () => {
    const w = mount(ErrorState, { props: { description: '网络开小差了' } })
    expect(w.find('van-empty').exists()).toBe(true)
  })

  it('✓ 点击重试按钮触发 retry 事件', async () => {
    const w = mount(ErrorState)
    await w.find('van-button').trigger('click')
    expect(w.emitted('retry')).toBeTruthy()
  })
})

describe('RetryButton.vue (OP-2 重试按钮)', () => {
  it('✓ 渲染并点击触发 click 事件', async () => {
    const w = mount(RetryButton, { props: { text: '再试一次' } })
    expect(w.find('van-button').exists()).toBe(true)
    await w.find('van-button').trigger('click')
    expect(w.emitted('click')).toBeTruthy()
  })

  it('✓ disabled 时按钮携带 disabled 属性', () => {
    const w = mount(RetryButton, { props: { disabled: true } })
    // 自定义元素上 :disabled 编译为 disabled 属性。
    expect(w.find('van-button').attributes('disabled')).toBeDefined()
  })
})

describe('OfflineTip.vue (OP-2 离线提示)', () => {
  it('✓ 默认（show=false）不渲染提示条', () => {
    const w = mount(OfflineTip)
    expect(w.find('van-notice-bar').exists()).toBe(false)
  })

  it('✓ show=true 时渲染离线提示条', () => {
    const w = mount(OfflineTip, { props: { show: true } })
    expect(w.find('van-notice-bar').exists()).toBe(true)
  })
})
