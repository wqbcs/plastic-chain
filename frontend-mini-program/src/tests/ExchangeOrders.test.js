/**
 * ExchangeOrders.test.js - 「我的兑换订单」组件级用例
 *   - PENDING：展示自提码/商品名/状态；取消成功后刷新列表并隐藏自提码
 *   - 取消返回 409：给出可读提示（不是「网络错误」），列表与状态保持
 *   - 空列表：渲染空态，不出现取消按钮
 *
 * 后端列表返回的是 ExchangeOrder 原始字段（无 item_name/points_spent），
 * 商品名由页面用既有 GET /exchange-items/:id 解析，这里 mock 详情接口。
 */
import { describe, it, expect, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { installI18n, useI18nStore } from '@/locale/i18n'
import api from '@/api'
import ExchangeOrders from '@/pages/ExchangeOrders.vue'

const pendingOrder = {
  id: 1,
  order_no: 'ORD-20261103-0001',
  item_id: 7,
  quantity: 1,
  total_points: 50,
  status: 'PENDING',
  self_pickup_code: 'ABC123XYZ789',
  pickup_expiry_at: '2026-12-01T00:00:00Z',
  created_at: '2026-11-03T00:00:00Z',
}

async function renderOrders() {
  const pinia = createPinia()
  const wrapper = mount(ExchangeOrders, { global: { plugins: [pinia, installI18n] } })
  // installI18n 会按 navigator.language 自动切语言（jsdom 为 en-US），装完再固定中文。
  useI18nStore(pinia).setLocale('zh-CN')
  await flushPromises()
  return wrapper
}

async function clickCancel(wrapper) {
  await wrapper.find('.cancel-btn').trigger('click')
  await flushPromises()
}

describe('ExchangeOrders · 用户侧兑换订单', () => {
  beforeEach(() => {
    localStorage.clear()
  })

  it('PENDING 显示自提码，取消成功后刷新列表为已取消', async () => {
    api.listExchangeOrders
      .mockResolvedValueOnce({ items: [pendingOrder] })
      .mockResolvedValueOnce({ items: [{ ...pendingOrder, status: 'CANCELLED' }] })
    api.getExchangeItem.mockResolvedValue({ item: { name: '环保水杯' } })
    api.cancelExchangeOrder.mockResolvedValue({ status: 'CANCELLED', points_refunded: 50 })

    const wrapper = await renderOrders()
    await flushPromises()

    expect(wrapper.find('.order-name').text()).toBe('环保水杯')
    expect(wrapper.find('.order-status').text()).toBe('待自提')
    expect(wrapper.find('.pickup-code').text()).toBe('ABC123XYZ789')
    expect(wrapper.find('.cancel-btn').exists()).toBe(true)

    await clickCancel(wrapper)

    expect(api.cancelExchangeOrder).toHaveBeenCalledWith(1)
    // 成功后重新拉列表（第二次返回 CANCELLED）
    expect(api.listExchangeOrders).toHaveBeenCalledTimes(2)
    expect(wrapper.find('.order-status').text()).toBe('已取消')
    expect(wrapper.find('.pickup-code').exists()).toBe(false)
    expect(wrapper.find('.order-note').text()).toContain('积分与库存已退回')
    expect(wrapper.find('.cancel-btn').exists()).toBe(false)

    wrapper.unmount()
  })

  it('取消返回 409 时给出可读冲突提示，而不是网络错误', async () => {
    api.listExchangeOrders.mockResolvedValue({ items: [pendingOrder] })
    api.getExchangeItem.mockResolvedValue({ item: { name: '环保水杯' } })
    api.cancelExchangeOrder.mockRejectedValue({ response: { status: 409 } })

    const wrapper = await renderOrders()
    await flushPromises()

    await clickCancel(wrapper)

    expect(wrapper.find('.order-error').text()).toBe('该订单已核销或已取消，无法再取消')
    expect(wrapper.find('.order-error').text()).not.toContain('网络')
    // 409 不改变本地列表：仍是待自提，取消按钮保留
    expect(wrapper.find('.order-status').text()).toBe('待自提')
    expect(wrapper.find('.cancel-btn').exists()).toBe(true)

    wrapper.unmount()
  })

  it('空列表渲染空态，且不出现取消按钮', async () => {
    api.listExchangeOrders.mockResolvedValue({ items: [] })

    const wrapper = await renderOrders()
    await flushPromises()

    expect(wrapper.find('.orders-empty').exists()).toBe(true)
    expect(wrapper.find('.orders-empty').text()).toContain('暂无兑换订单')
    expect(wrapper.find('.cancel-btn').exists()).toBe(false)

    wrapper.unmount()
  })
})
