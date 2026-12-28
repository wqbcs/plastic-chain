/**
 * Mall 余额层级回归：GET /users/me 真实响应是 { user: { points_balance } }。
 * 旧代码直接读 userInfo.points_balance（恒为 0），会误判余额不足、也无法兑换。
 * 这里直接挂载真实页面，分别渲染余额 0 与 500 两种状态。
 */

import { describe, it, expect, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { installI18n } from '@/locale/i18n'
import api from '@/api'
import Mall from '@/pages/Mall.vue'

function mockApi(balance) {
  // 已登录：页面要用 isLoggedIn 区分「没登录」和「积分不足」，
  // 未登录时不该把每件商品都说成「差 N 分」。
  api.isLoggedIn.mockReturnValue(true)
  api.getUserMe.mockResolvedValue({ user: { points_balance: balance } })
  api.listExchangeItems.mockResolvedValue({ items: [] })
  api.getRecoveryPoints.mockResolvedValue({ items: [] })
}

async function renderMall(balance) {
  mockApi(balance)
  // 与 main.js 相同的顺序：Pinia 先装，再装依赖 Store 的 i18n
  const wrapper = mount(Mall, { global: { plugins: [createPinia(), installI18n] } })
  await flushPromises()
  return wrapper
}

describe('Mall · 积分余额层级', () => {
  beforeEach(() => {
    localStorage.clear()
  })

  it('余额为 0 时渲染 0，不报错、不崩', async () => {
    const wrapper = await renderMall(0)
    expect(wrapper.find('.balance-amount').text()).toContain('0')
    wrapper.unmount()
  })

  it('余额为 500 时渲染 500（证明读到了 user.points_balance）', async () => {
    const wrapper = await renderMall(500)
    expect(wrapper.find('.balance-amount').text()).toContain('500')
    wrapper.unmount()
  })
})
