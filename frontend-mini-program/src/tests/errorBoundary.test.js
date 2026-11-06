/**
 * errorBoundary.test.js - 错误边界工具与组件测试
 *   - useErrorBoundary 组合式：成功 / 失败 / 重置
 *   - captureError 结构化载荷
 *   - ErrorBoundary.vue 错误兜底渲染与重试
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import { useErrorBoundary, captureError } from '@/utils/errorBoundary'
import ErrorBoundary from '@/components/ErrorBoundary.vue'
import { useI18nStore } from '@/locale/i18n'

beforeEach(() => {
  setActivePinia(createPinia())
  useI18nStore().setLocale('zh-CN')
})

describe('errorBoundary.js - 组合式与捕获', () => {
  it('✓ useErrorBoundary: 成功路径不置错误', async () => {
    const eb = useErrorBoundary()
    const result = await eb.run(async () => 123)
    expect(result).toBe(123)
    expect(eb.hasError.value).toBe(false)
    expect(eb.error.value).toBeNull()
    expect(eb.loading.value).toBe(false)
  })

  it('✓ useErrorBoundary: 失败路径捕获错误并复位 loading', async () => {
    const onError = vi.fn()
    const eb = useErrorBoundary({ onError })
    const err = new Error('boom')
    const result = await eb.run(async () => {
      throw err
    })
    expect(result).toBeNull()
    expect(eb.hasError.value).toBe(true)
    expect(eb.error.value).toBe(err)
    expect(eb.loading.value).toBe(false)
    expect(onError).toHaveBeenCalledWith(err)
  })

  it('✓ useErrorBoundary: reset 清空错误', async () => {
    const onReset = vi.fn()
    const eb = useErrorBoundary({ onReset })
    await eb.run(async () => {
      throw new Error('x')
    })
    expect(eb.hasError.value).toBe(true)
    eb.reset()
    expect(eb.hasError.value).toBe(false)
    expect(eb.error.value).toBeNull()
    expect(onReset).toHaveBeenCalled()
  })

  it('✓ captureError 返回结构化载荷（含设备 / 页面栈）', () => {
    const payload = captureError(new Error('oops'), { page: 'Test' })
    expect(payload.message).toBe('oops')
    expect(typeof payload.device).toBe('object')
    expect(payload.context.page).toBe('Test')
    expect(typeof payload.time).toBe('string')
  })
})

describe('ErrorBoundary.vue - 错误兜底渲染', () => {
  it('✓ 无错误时渲染默认插槽内容', () => {
    const wrapper = mount(ErrorBoundary, {
      props: { error: null },
      slots: { default: '<div class="content">真实内容</div>' }
    })
    expect(wrapper.find('.content').exists()).toBe(true)
    expect(wrapper.find('.error-retry').exists()).toBe(false)
  })

  it('✓ 有错误时隐藏内容并显示重试按钮', () => {
    const wrapper = mount(ErrorBoundary, {
      props: { error: new Error('fail') },
      slots: { default: '<div class="content">真实内容</div>' }
    })
    expect(wrapper.find('.content').exists()).toBe(false)
    expect(wrapper.find('.error-panel').exists()).toBe(true)
    expect(wrapper.find('.error-retry').exists()).toBe(true)
  })

  it('✓ 点击重试触发 retry 事件', async () => {
    const wrapper = mount(ErrorBoundary, {
      props: { error: new Error('fail') },
      slots: { default: '<div class="content">真实内容</div>' }
    })
    await wrapper.find('.error-retry').trigger('click')
    expect(wrapper.emitted('retry')).toBeTruthy()
    expect(wrapper.find('.error-retry').exists()).toBe(true)
  })

  it('✓ 自动捕获子组件渲染异常（onErrorCaptured）', async () => {
    const Boom = {
      template: '<div>never</div>',
      setup() {
        throw new Error('child-boom')
      }
    }
    const wrapper = mount(ErrorBoundary, {
      slots: { default: Boom }
    })
    await nextTick()
    expect(wrapper.find('.error-panel').exists()).toBe(true)
  })
})
