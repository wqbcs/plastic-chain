/**
 * 附近回收点页面（MapNearby.vue）行为测试。
 *
 * 这里守的是三条很容易被「优化」掉的契约：
 *   1. 定位失败时**不许**带 (0,0) 请求后端（那会把距离算成 1 万多公里）；
 *   2. 没有距离时列表显示「—」，不显示 0 m；
 *   3. 地图组件按需加载、只接收数据，不自己发请求。
 */
import { mount, flushPromises } from '@vue/test-utils'
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'

vi.mock('@/api/map', () => ({
  getNearby: vi.fn(),
  openNavigation: vi.fn(),
}))

vi.mock('@/utils/geo', () => ({
  locate: vi.fn(),
}))

import MapNearby from '@/pages/MapNearby.vue'
import { getNearby, openNavigation } from '@/api/map'
import { locate } from '@/utils/geo'

const POINTS = [
  {
    id: 1,
    name: '兰工坪校区东门回收点',
    address: '兰州市七里河区兰工坪校区东门',
    lat: 36.054778,
    lng: 103.777496,
    status: 'ACTIVE',
    opening_hours: '07:30-21:30',
    current_stock_kg: 12,
    capacity_per_day_kg: 120,
    distance_m: 320,
  },
  {
    id: 2,
    name: '兰州西站回收点',
    address: '兰州市七里河区兰州西站',
    lat: 36.068819,
    lng: 103.752106,
    status: 'ACTIVE',
    opening_hours: '06:30-22:30',
    current_stock_kg: 64,
    capacity_per_day_kg: 80,
    distance_m: 2100,
  },
]

const STUBS = {
  PointMap: { name: 'PointMap', props: ['points', 'origin', 'activeId'], template: '<div class="stub-map" />' },
  'van-nav-bar': true,
  'van-icon': true,
  'van-button': { template: '<button><slot /></button>' },
  'van-loading': { template: '<div class="stub-loading"><slot /></div>' },
  'van-pull-refresh': { template: '<div><slot /></div>' },
  'van-empty': { props: ['description'], template: '<div class="stub-empty">{{ description }}</div>' },
}

function mountPage() {
  return mount(MapNearby, { global: { stubs: STUBS } })
}

beforeEach(() => {
  setActivePinia(createPinia())
  vi.clearAllMocks()
  global.wx = undefined
})

describe('MapNearby - 定位成功路径', () => {
  beforeEach(() => {
    locate.mockResolvedValue({ lat: 36.054, lng: 103.777, source: 'browser' })
    getNearby.mockResolvedValue({ origin: { lat: 36.054, lng: 103.777 }, points: POINTS, count: 2 })
  })

  it('把定位坐标传给接口，而不是 (0,0)', async () => {
    mountPage()
    await flushPromises()
    expect(getNearby).toHaveBeenCalledWith(36.054, 103.777, 20)
  })

  it('渲染真实点位与距离文案', async () => {
    const wrapper = mountPage()
    await flushPromises()
    const text = wrapper.text()
    expect(text).toContain('兰工坪校区东门回收点')
    expect(text).toContain('320 m')
    expect(text).toContain('2.1 km')
    expect(text).toContain('07:30-21:30')
  })

  it('地图组件只接收数据（points / origin / activeId 由页面下发）', async () => {
    const wrapper = mountPage()
    await flushPromises()
    const map = wrapper.findComponent({ name: 'PointMap' })
    expect(map.exists()).toBe(true)
    expect(map.props('points')).toHaveLength(2)
    expect(map.props('origin')).toMatchObject({ lat: 36.054, lng: 103.777 })
  })

  it('默认选中最近的一个点位', async () => {
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.findComponent({ name: 'PointMap' }).props('activeId')).toBe(1)
  })
})

describe('MapNearby - 定位失败降级', () => {
  beforeEach(() => {
    locate.mockResolvedValue(null)
    getNearby.mockResolvedValue({
      origin: null,
      points: POINTS.map((p) => ({ ...p, distance_m: null })),
      count: 2,
    })
  })

  it('不带坐标请求：两个参数都是 null，绝不回落 (0,0)', async () => {
    mountPage()
    await flushPromises()
    expect(getNearby).toHaveBeenCalledWith(null, null, 20)
  })

  it('距离未知时显示「—」，不显示 0 m 或上万公里', async () => {
    const wrapper = mountPage()
    await flushPromises()
    const text = wrapper.text()
    expect(text).toContain('—')
    expect(text).not.toContain('0 m')
    expect(text).not.toMatch(/\d{4,}\.\d km/)
  })

  it('给出「获取我的位置」入口，允许重试定位', async () => {
    const wrapper = mountPage()
    await flushPromises()
    const tip = wrapper.find('.geo-tip')
    expect(tip.exists()).toBe(true)
    const trigger = tip.findAll('*').at(-1)
    await trigger.trigger('click')
    await flushPromises()
    expect(locate.mock.calls.length).toBeGreaterThan(1)
  })
})

describe('MapNearby - 交互', () => {
  beforeEach(() => {
    locate.mockResolvedValue({ lat: 36.054, lng: 103.777, source: 'browser' })
    getNearby.mockResolvedValue({ origin: { lat: 36.054, lng: 103.777 }, points: POINTS, count: 2 })
  })

  it('点击列表卡片把该点位设为 active（地图与列表联动）', async () => {
    const wrapper = mountPage()
    await flushPromises()
    const cards = wrapper.findAll('.pt-card')
    expect(cards).toHaveLength(2)
    await cards[1].trigger('click')
    expect(wrapper.findComponent({ name: 'PointMap' }).props('activeId')).toBe(2)
    expect(cards[1].classes()).toContain('is-active')
  })

  it('点击导航按钮时用该点位坐标调起导航', async () => {
    const wrapper = mountPage()
    await flushPromises()
    const navs = wrapper.findAll('.pt-nav')
    await navs[0].trigger('click')
    expect(openNavigation).toHaveBeenCalledTimes(1)
    expect(openNavigation.mock.calls[0][0]).toMatchObject({ lat: POINTS[0].lat, lng: POINTS[0].lng })
    // 第二个参数是浏览器兜底链接
    expect(openNavigation.mock.calls[0][1]).toContain('position=103.777496,36.054778')
  })
})
