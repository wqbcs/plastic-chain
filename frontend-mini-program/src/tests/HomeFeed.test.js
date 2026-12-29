/**
 * HomeFeed.test.js - 首页「今日动态」真实性回归
 *
 * 守三件事：
 *   1. 动态数字/列表必须原样来自 GET /feed/recent 的 data 块，前端不做任何放大；
 *   2. 聚合为 0 时展示如实空态，不编造"XX 人参与"这类社交证明；
 *   3. 接口没有数据（feed=null）时整块不渲染，不出现占位假数据。
 */
import { describe, it, expect, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import HomeFeed from '@/components/HomeFeed.vue'
import { useI18nStore } from '@/locale/i18n'

beforeEach(() => {
  setActivePinia(createPinia())
  useI18nStore().setLocale('zh-CN')
})

function render(feed) {
  return mount(HomeFeed, { props: { feed } })
}

describe('HomeFeed · 今日动态只讲真实数据', () => {
  it('按后端聚合原样展示今日回收量、本周减碳、参与人数与动态', () => {
    const recent = new Date(Date.now() - 3 * 60000).toISOString()
    const hourAgo = new Date(Date.now() - 60 * 60000).toISOString()
    const wrapper = render({
      today_total_recycled_kg: 2.5,
      this_week_carbon_reduction_kg: 1.2,
      total_participants: 3,
      recent_activities: [
        { kind: 'recycle', material_type: 'PET', anonymous: true, acted_at: recent },
        { kind: 'exchange', item_name: 'Recycled Water Bottle', anonymous: true, acted_at: hourAgo },
      ],
    })

    expect(wrapper.find('.feed-section').exists()).toBe(true)
    expect(wrapper.text()).toContain('2.5')
    expect(wrapper.text()).toContain('1.2')
    expect(wrapper.text()).toContain('3 人参与')
    const items = wrapper.findAll('.feed-item')
    expect(items.length).toBe(2)
    expect(items[0].text()).toContain('投放了PET 塑料瓶')
    expect(items[0].text()).toContain('分钟前')
    expect(items[1].text()).toContain('兑换了Recycled Water Bottle')
    expect(items[1].text()).toContain('小时前')
  })

  it('未知材质码与空商品名安全降级，不臆造译名', () => {
    const recent = new Date(Date.now() - 5 * 60000).toISOString()
    const wrapper = render({
      today_total_recycled_kg: 0,
      this_week_carbon_reduction_kg: 0,
      total_participants: 1,
      recent_activities: [
        { kind: 'recycle', material_type: 'rPET', anonymous: true, acted_at: recent },
        { kind: 'exchange', item_name: '', anonymous: true, acted_at: recent },
      ],
    })

    const items = wrapper.findAll('.feed-item')
    expect(items.length).toBe(2)
    expect(items[0].text()).toContain('rPET')
    expect(items[1].text()).toContain('积分好物')
  })

  it('聚合为 0 时展示如实空态，不伪造参与人数之外的任何数字', () => {
    const wrapper = render({
      today_total_recycled_kg: 0,
      this_week_carbon_reduction_kg: 0,
      total_participants: 0,
      recent_activities: [],
    })

    expect(wrapper.find('.feed-empty').exists()).toBe(true)
    expect(wrapper.text()).toContain('今天还没有回收动态')
    expect(wrapper.findAll('.feed-item').length).toBe(0)
    expect(wrapper.text()).toContain('0 人参与')
    expect(wrapper.text()).not.toMatch(/\d+%/)
  })

  it('没有 feed 数据时整块不渲染，首页也不会出现占位内容', () => {
    const wrapper = render(null)

    expect(wrapper.find('.feed-section').exists()).toBe(false)
    expect(wrapper.text()).toBe('')
  })

  it('后端返回字符串数字或缺失字段时安全降级为 0，不抛异常', () => {
    const wrapper = render({
      today_total_recycled_kg: '1.5',
      recent_activities: null,
    })

    expect(wrapper.text()).toContain('1.5')
    expect(wrapper.text()).toContain('0.0')
    expect(wrapper.text()).toContain('0 人参与')
    expect(wrapper.find('.feed-empty').exists()).toBe(true)
  })

  it('口径写在脸上：全站数字与「我的」数字不混排', () => {
    const wrapper = render({
      today_total_recycled_kg: 0,
      this_week_carbon_reduction_kg: 56.1,
      total_participants: 17,
      recent_activities: [],
    })

    // 这一块全是全站口径：标题与两个数字都得带「全站」，并有一句说明不含本人记录
    expect(wrapper.find('.feed-scope').text()).toContain('全站')
    expect(wrapper.text()).toContain('全站今日回收')
    expect(wrapper.text()).toContain('全站本周减碳')
    const labels = wrapper.findAll('.feed-stat-label').map((n) => n.text())
    expect(labels.every((s) => s.includes('全站'))).toBe(true)
  })

  it('动态默认折叠成 3 条，展开才铺满，不用二次请求', async () => {
    const at = new Date(Date.now() - 5 * 60000).toISOString()
    const activities = Array.from({ length: 8 }, () => ({
      kind: 'recycle',
      material_type: 'PET',
      anonymous: true,
      acted_at: at,
    }))
    const wrapper = render({
      today_total_recycled_kg: 3.2,
      this_week_carbon_reduction_kg: 1.1,
      total_participants: 4,
      recent_activities: activities,
    })

    expect(wrapper.findAll('.feed-item').length).toBe(3)
    expect(wrapper.find('.feed-toggle').text()).toContain('5')

    await wrapper.find('.feed-toggle').trigger('click')
    expect(wrapper.findAll('.feed-item').length).toBe(8)
    expect(wrapper.find('.feed-toggle').text()).toBe('收起')
  })
})
