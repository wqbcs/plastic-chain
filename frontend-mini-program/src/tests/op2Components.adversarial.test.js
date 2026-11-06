/**
 * op2Components.adversarial.test.js - OP-2 四态组件对抗性单测
 *   目标：异常 props（空 retry 回调 / slot 未传 / 非预期类型）下组件不崩。
 *   - EmptyState.vue：默认（无 #retry 插槽）/ offline / 异常 props / 点击无监听
 *   - ErrorState.vue：点击无 retry 监听 / show 切换触发 click / 异常 description
 *   - RetryButton.vue：点击无 click 监听
 *   - OfflineTip.vue：show 为非布尔
 */
import { describe, it, expect, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import ErrorState from '@/components/ErrorState.vue'
import RetryButton from '@/components/RetryButton.vue'
import OfflineTip from '@/components/OfflineTip.vue'
import EmptyState from '@/components/EmptyState.vue'
import { useI18nStore } from '@/locale/i18n'

beforeEach(() => {
  setActivePinia(createPinia())
  useI18nStore().setLocale('zh-CN')
})

describe('EmptyState.vue (OP-2 对抗 - 异常 props 不崩)', () => {
  it('✓ 默认渲染（无 #retry 插槽）不崩', () => {
    const w = mount(EmptyState)
    expect(w.find('van-empty').exists()).toBe(true)
  })

  it('✓ offline=true 展示离线提示条', () => {
    const w = mount(EmptyState, { props: { offline: true } })
    expect(w.find('van-notice-bar').exists()).toBe(true)
  })

  it('✓ showRetry=true 但无 retry 监听 -> 点击不抛，且发出 retry 事件', async () => {
    const w = mount(EmptyState, { props: { showRetry: true } })
    expect(() => w.find('van-button').trigger('click')).not.toThrow()
    expect(w.emitted('retry')).toBeTruthy()
  })

  it('✓ 异常 props（description=null / image=123）不崩', () => {
    expect(() => mount(EmptyState, { props: { description: null, image: 123 } })).not.toThrow()
  })
})

describe('ErrorState.vue (OP-2 对抗 - 空回调 / 无监听)', () => {
  it('✓ 点击重试但无 retry 监听 -> 不抛，且发出 retry 事件', async () => {
    const w = mount(ErrorState)
    expect(() => w.find('van-button').trigger('click')).not.toThrow()
    expect(w.emitted('retry')).toBeTruthy()
  })

  it('✓ show 由 true 切到 false 触发 click（不崩）', async () => {
    const w = mount(ErrorState, { props: { show: true } })
    await w.setProps({ show: false })
    expect(w.emitted('click')).toBeTruthy()
  })

  it('✓ 异常 description（null）不崩', () => {
    expect(() => mount(ErrorState, { props: { description: null } })).not.toThrow()
  })
})

describe('RetryButton.vue (OP-2 对抗 - 无 click 监听)', () => {
  it('✓ 点击但无 click 监听 -> 不抛，且发出 click 事件', async () => {
    const w = mount(RetryButton)
    expect(() => w.find('van-button').trigger('click')).not.toThrow()
    expect(w.emitted('click')).toBeTruthy()
  })

  it('✓ text 为 null 时不崩', () => {
    expect(() => mount(RetryButton, { props: { text: null } })).not.toThrow()
  })
})

describe('OfflineTip.vue (OP-2 对抗 - 异常 props)', () => {
  it('✓ show 为非布尔（undefined / 字符串）不崩', () => {
    expect(() => mount(OfflineTip, { props: { show: undefined } })).not.toThrow()
    expect(() => mount(OfflineTip, { props: { show: 'yes' } })).not.toThrow()
  })
})
