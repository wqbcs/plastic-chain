/**
 * ExchangeOrders.test.js - 「我的兑换订单」组件级用例
 *   - PENDING：直接渲染列表返回的 item_name/自提码；取消成功后刷新为已取消
 *   - 取消返回 409：给出可读提示（不是「网络错误」），列表与状态保持
 *   - 空列表：渲染空态，不出现取消按钮
 *   - 加载更多：has_more=true 时追加下一页（不替换），翻完隐藏按钮
 *
 * 列表接口已直接返回 item_name/item_image_url/pickup_point_name，页面不再逐单
 * 调 GET /exchange-items/:id，因此测试也不 mock getExchangeItem。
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
  item_name: '环保水杯',
  item_image_url: '',
  quantity: 1,
  total_points: 50,
  pickup_point_id: 1,
  pickup_point_name: '一号自提点',
  supply_type: 'PARTNER_PICKUP',
  status: 'PENDING',
  self_pickup_code: 'ABC123XYZ789',
  pickup_expiry_at: '2026-12-01T00:00:00Z',
  created_at: '2026-11-03T00:00:00Z',
}

const secondOrder = {
  ...pendingOrder,
  id: 2,
  order_no: 'ORD-20261103-0002',
  item_name: '再生笔记本',
  self_pickup_code: 'SECONDCODE02',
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

  it('PENDING 直接渲染 item_name 与自提码，取消成功后刷新为已取消', async () => {
    api.listExchangeOrders
      .mockResolvedValueOnce({ items: [pendingOrder], pagination: { has_more: false } })
      .mockResolvedValueOnce({
        items: [{ ...pendingOrder, status: 'CANCELLED' }],
        pagination: { has_more: false },
      })
    api.cancelExchangeOrder.mockResolvedValue({ status: 'CANCELLED', points_refunded: 50 })

    const wrapper = await renderOrders()
    await flushPromises()

    expect(wrapper.find('.order-name').text()).toBe('环保水杯')
    expect(wrapper.find('.order-status').text()).toBe('待自提')
    expect(wrapper.find('.pickup-code').text()).toBe('ABC123XYZ789')
    expect(wrapper.find('.load-more').exists()).toBe(false)
    // 图片缺失时的占位
    expect(wrapper.find('.order-image--empty').text()).toBe('暂无图片')

    await clickCancel(wrapper)

    expect(api.cancelExchangeOrder).toHaveBeenCalledWith(1)
    expect(api.listExchangeOrders).toHaveBeenCalledTimes(2)
    expect(wrapper.find('.order-status').text()).toBe('已取消')
    expect(wrapper.find('.pickup-code').exists()).toBe(false)
    expect(wrapper.find('.order-note').text()).toContain('积分与库存已退回')
    expect(wrapper.find('.cancel-btn').exists()).toBe(false)

    wrapper.unmount()
  })

  it('取消返回 409 时给出可读冲突提示，而不是网络错误', async () => {
    api.listExchangeOrders.mockResolvedValue({ items: [pendingOrder], pagination: { has_more: false } })
    api.cancelExchangeOrder.mockRejectedValue({ response: { status: 409 } })

    const wrapper = await renderOrders()
    await flushPromises()

    await clickCancel(wrapper)

    expect(wrapper.find('.order-error').text()).toBe('该订单已核销或已取消，无法再取消')
    expect(wrapper.find('.order-error').text()).not.toContain('网络')
    expect(wrapper.find('.order-status').text()).toBe('待自提')
    expect(wrapper.find('.cancel-btn').exists()).toBe(true)

    wrapper.unmount()
  })

  it('空列表渲染空态，且不出现取消按钮/加载更多', async () => {
    api.listExchangeOrders.mockResolvedValue({ items: [], pagination: { has_more: false } })

    const wrapper = await renderOrders()
    await flushPromises()

    expect(wrapper.find('.orders-empty').exists()).toBe(true)
    expect(wrapper.find('.empty-desc').text()).toContain('暂无兑换订单')
    expect(wrapper.find('.empty-cta').exists()).toBe(true)
    expect(wrapper.find('.cancel-btn').exists()).toBe(false)
    expect(wrapper.find('.load-more').exists()).toBe(false)

    wrapper.unmount()
  })

  it('has_more=true 时加载更多追加下一页，翻完后按钮隐藏', async () => {
    api.listExchangeOrders
      .mockResolvedValueOnce({ items: [pendingOrder], pagination: { has_more: true } })
      .mockResolvedValueOnce({ items: [secondOrder], pagination: { has_more: false } })

    const wrapper = await renderOrders()
    await flushPromises()

    expect(wrapper.findAll('.order-card')).toHaveLength(1)
    expect(wrapper.find('.load-more').exists()).toBe(true)

    await wrapper.find('.load-more').trigger('click')
    await flushPromises()

    // 第二页追加而非替换
    expect(wrapper.findAll('.order-card')).toHaveLength(2)
    const names = wrapper.findAll('.order-name').map((n) => n.text())
    expect(names).toEqual(['环保水杯', '再生笔记本'])
    expect(api.listExchangeOrders).toHaveBeenLastCalledWith({ page: 2, page_size: 20 })
    expect(wrapper.find('.load-more').exists()).toBe(false)

    wrapper.unmount()
  })
})
