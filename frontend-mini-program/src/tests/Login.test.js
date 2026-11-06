/**
 * Login.test.js - H5 演示登录渲染与身份稳定性
 *
 * 守两件事：
 *   1. 没有微信容器时必须显示"演示登录"提示，不能冒充真实微信授权；
 *   2. 连续两次点击登录传给后端的 code 必须一致（旧实现用 Date.now()，每次不同）。
 */
import { describe, it, expect, beforeEach, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: vi.fn() })
}))

vi.mock('vant', () => ({
  showToast: vi.fn(),
  Dialog: { confirm: vi.fn(() => Promise.resolve()) }
}))

vi.mock('@/locale/i18n', () => ({
  useI18nStore: () => ({ t: (key) => key })
}))

vi.mock('@/api', () => ({
  default: {
    wechatLogin: vi.fn(async () => ({})),
    getUserMe: vi.fn(async () => ({ user: { nickname: '塑链用户ABCD' } }))
  }
}))

import api from '@/api'
import Login from '@/pages/Login.vue'

describe('Login · H5 演示态', () => {
  beforeEach(() => {
    localStorage.clear()
    delete globalThis.wx
    vi.clearAllMocks()
  })

  it('显示演示登录提示，而不是冒充微信授权', () => {
    const wrapper = mount(Login)
    expect(wrapper.find('.login-demo-note').exists()).toBe(true)
    expect(wrapper.text()).toContain('login.demo_notice')
  })

  it('连续两次登录使用同一个本机 guest code', async () => {
    const wrapper = mount(Login)

    await wrapper.find('van-button').trigger('click')
    await flushPromises()
    const firstCode = api.wechatLogin.mock.calls[0][0]

    await wrapper.find('van-button').trigger('click')
    await flushPromises()
    const secondCode = api.wechatLogin.mock.calls[1][0]

    expect(firstCode).toMatch(/^guest_/)
    expect(secondCode).toBe(firstCode)
    expect(localStorage.getItem('sulian_guest_code')).toBe(firstCode)
  })
})
