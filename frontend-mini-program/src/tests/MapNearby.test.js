/**
 * 附近回收点页面（MapNearby.vue）行为测试。
 *
 * 这里守的是几条很容易被「优化」掉的契约：
 *   1. 定位失败时**不许**带 (0,0) 请求后端（那会把距离算成 1 万多公里）；
 *   2. 没有距离时列表显示「—」，不显示 0 m；
 *   3. 地图组件按需加载、只接收数据，不自己发请求；
 *   4. 定位失败的**原因**必须变成用户能照做的提示，重试失败必须有可见反馈
 *      （否则按钮点下去看起来毫无反应）；
 *   5. 定位被拒时可以在地图上手动选点，且必须标明这不是系统定位。
 */
import { mount, flushPromises } from '@vue/test-utils'
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'
import { useRouter } from 'vue-router'

vi.mock('@/api/map', () => ({
  getNearby: vi.fn(),
  openNavigation: vi.fn(),
}))

vi.mock('@/utils/geo', () => ({
  locateWithReason: vi.fn(),
  permissionState: vi.fn(),
  LOCATION_REASON: {
    OK: 'ok',
    UNSUPPORTED: 'unsupported',
    DENIED: 'denied',
    UNAVAILABLE: 'unavailable',
    TIMEOUT: 'timeout',
    INVALID: 'invalid',
  },
  LOCATION_SOURCE: { WECHAT: 'wechat', BROWSER: 'browser', MANUAL: 'manual' },
  PERMISSION_STATE: { GRANTED: 'granted', PROMPT: 'prompt', DENIED: 'denied', UNKNOWN: 'unknown' },
}))

vi.mock('vant', () => ({
  __esModule: true,
  default: { install: () => {} },
  showToast: vi.fn(),
}))

import MapNearby from '@/pages/MapNearby.vue'
import { getNearby, openNavigation } from '@/api/map'
import { locateWithReason, permissionState } from '@/utils/geo'
import { showToast } from 'vant'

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
    service_radius_m: 602,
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
    service_radius_m: 538,
  },
]

const STUBS = {
  PointMap: {
    name: 'PointMap',
    props: ['points', 'origin', 'activeId', 'pickMode', 'pickHint', 'showService', 'serviceLegend', 'popupMeta'],
    emits: ['select', 'pick'],
    template: '<div class="stub-map" />',
  },
  'van-nav-bar': true,
  'van-icon': true,
  'van-button': { props: ['loading'], template: '<button><slot /></button>' },
  'van-loading': { template: '<div class="stub-loading"><slot /></div>' },
  'van-pull-refresh': { template: '<div><slot /></div>' },
  'van-empty': { props: ['description'], template: '<div class="stub-empty">{{ description }}</div>' },
}

function mountPage() {
  return mount(MapNearby, { global: { stubs: STUBS } })
}

function mockLocated() {
  locateWithReason.mockResolvedValue({ point: { lat: 36.054, lng: 103.777, source: 'browser' }, reason: 'ok' })
  getNearby.mockResolvedValue({ origin: { lat: 36.054, lng: 103.777 }, points: POINTS, count: 2 })
}

function mockDenied(pointsWithoutDistance = false) {
  locateWithReason.mockResolvedValue({ point: null, reason: 'denied' })
  getNearby.mockResolvedValue({
    origin: null,
    points: pointsWithoutDistance ? POINTS.map((p) => ({ ...p, distance_m: null })) : POINTS,
    count: 2,
  })
}

beforeEach(() => {
  setActivePinia(createPinia())
  vi.clearAllMocks()
  global.wx = undefined
  // 默认：站点已被明确阻止（最常见的一种 code=1）
  permissionState.mockResolvedValue('denied')
})

describe('MapNearby - 定位成功路径', () => {
  beforeEach(mockLocated)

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

  it('定位成功时不显示权限提示条', async () => {
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('.geo-tip').exists()).toBe(false)
  })
})

describe('MapNearby - 定位失败降级', () => {
  beforeEach(() => mockDenied(true))

  it('不带坐标请求：两个参数都是 null，绝不回落 (0,0)', async () => {
    mountPage()
    await flushPromises()
    expect(getNearby).toHaveBeenCalledWith(null, null, 20)
  })

  it('距离未知时不编造距离：不显示 0 m 或上万公里，也不留一枚「—」占位', async () => {
    const wrapper = mountPage()
    await flushPromises()
    const text = wrapper.text()
    expect(text).not.toContain('0 m')
    expect(text).not.toMatch(/\d{4,}\.\d km/)
    // 未知距离直接不渲染这枚 chip（比挂一个「—」更安静）；
    // 一旦渲染，里面必须是真数字。
    wrapper.findAll(".pt-dist").forEach((chip) => expect(chip.text()).toMatch(/\d/))
  })

  it('把失败原因翻成可行动提示，而不是笼统的「定位失败」', async () => {
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('.geo-tip').text()).toContain('浏览器已阻止定位')
  })

  it('权限状态是 prompt（根本没弹过框）时换文案，不再让用户去地址栏找开关', async () => {
    permissionState.mockResolvedValue('prompt')
    const wrapper = mountPage()
    await flushPromises()
    const text = wrapper.find('.geo-tip').text()
    expect(text).toContain('没有弹出授权框')
    expect(text).not.toContain('地址栏的权限图标')
  })

  it('权限已允许但系统定位关闭时，指向系统设置而不是浏览器', async () => {
    permissionState.mockResolvedValue('granted')
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('.geo-tip').text()).toContain('系统定位服务关着')
  })

  it('给出「获取我的位置」入口，允许重试定位', async () => {
    const wrapper = mountPage()
    await flushPromises()
    const trigger = wrapper.findAll('.geo-tip__actions van-button').at(0)
    await trigger.trigger('click')
    await flushPromises()
    expect(locateWithReason.mock.calls.length).toBeGreaterThan(1)
  })
})

describe('MapNearby - 重试反馈', () => {
  it('重试仍被拒：toast 说明原因是权限被阻止（点下去必须有反应）', async () => {
    mockDenied(true)
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.findAll('.geo-tip__actions van-button').at(0).trigger('click')
    await flushPromises()
    expect(showToast).toHaveBeenCalledTimes(1)
    expect(showToast.mock.calls[0][0]).toContain('浏览器已阻止定位')
  })

  it('重试成功：toast 告知已定位，并按新坐标重新请求', async () => {
    mockDenied(true)
    const wrapper = mountPage()
    await flushPromises()
    const firstCallCount = getNearby.mock.calls.length

    mockLocated()
    await wrapper.findAll('.geo-tip__actions van-button').at(0).trigger('click')
    await flushPromises()

    expect(showToast.mock.calls[0][0]).toContain('已定位')
    expect(getNearby.mock.calls.length).toBeGreaterThan(firstCallCount)
    expect(getNearby).toHaveBeenLastCalledWith(36.054, 103.777, 20)
    expect(wrapper.find('.geo-tip').exists()).toBe(false)
  })
})

describe('MapNearby - 手动选点（定位不可用时的兜底）', () => {
  beforeEach(() => mockDenied(true))

  it('点「在地图上选点」把地图切到选点模式，可再次点击取消', async () => {
    const wrapper = mountPage()
    await flushPromises()
    const pickBtn = wrapper.findAll('.geo-tip__actions van-button').at(1)
    await pickBtn.trigger('click')
    expect(wrapper.findComponent({ name: 'PointMap' }).props('pickMode')).toBe(true)
    await pickBtn.trigger('click')
    expect(wrapper.findComponent({ name: 'PointMap' }).props('pickMode')).toBe(false)
  })

  it('地图回传坐标后按该点算距离，并标明是手动位置', async () => {
    const wrapper = mountPage()
    await flushPromises()

    getNearby.mockResolvedValue({
      origin: { lat: 36.06, lng: 103.75 },
      points: POINTS.map((p) => ({ ...p, distance_m: 800 })),
      count: 2,
    })
    await wrapper.findComponent({ name: 'PointMap' }).vm.$emit('pick', { lat: 36.06, lng: 103.75 })
    await flushPromises()

    expect(getNearby).toHaveBeenLastCalledWith(36.06, 103.75, 20)
    expect(wrapper.findComponent({ name: 'PointMap' }).props('origin')).toMatchObject({
      lat: 36.06,
      lng: 103.75,
      source: 'manual',
    })
    expect(wrapper.find('.geo-tip--manual').exists()).toBe(true)
    expect(wrapper.text()).toContain('手动位置')
    expect(showToast.mock.calls[0][0]).toContain('已按你选的位置计算距离')
  })
})

describe('MapNearby - 交互', () => {
  beforeEach(mockLocated)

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

describe('MapNearby - 运营视角（服务圈 + 覆盖洞察）', () => {
  beforeEach(mockLocated)

  it('运营视角默认关闭：C 端首屏先给点位，选址分析不进默认态', async () => {
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.findComponent({ name: 'PointMap' }).props('showService')).toBe(false)
    expect(wrapper.find('.map-tool--layers').classes()).not.toContain('is-on')
    expect(wrapper.find('.coverage').exists()).toBe(false)
  })

  it('打开「运营视角」后服务圈与覆盖洞察一起出现，再点一次收回去', async () => {
    const wrapper = mountPage()
    await flushPromises()
    const toggle = wrapper.find('.map-tool--layers')
    expect(toggle.attributes('aria-label')).toContain('运营视角')

    await toggle.trigger('click')
    expect(wrapper.findComponent({ name: 'PointMap' }).props('showService')).toBe(true)
    expect(toggle.classes()).toContain('is-on')
    expect(toggle.attributes('aria-pressed')).toBe('true')
    expect(wrapper.find('.coverage').exists()).toBe(true)

    await toggle.trigger('click')
    expect(wrapper.findComponent({ name: 'PointMap' }).props('showService')).toBe(false)
    expect(wrapper.find('.coverage').exists()).toBe(false)
  })

  it('列表卡片给出步行时长估算（不是只有直线距离）', async () => {
    const wrapper = mountPage()
    await flushPromises()
    const labels = wrapper.findAll('.pt-walk').map((n) => n.text())
    // 320 m 直线 × 1.3625 ÷ 80 ≈ 5 分钟；2100 m ≈ 36 分钟
    expect(labels).toEqual(['步行约 5 分钟', '步行约 36 分钟'])
  })

  it('没有距离时不显示步行估算，避免「步行约 1 分钟」这类假精确', async () => {
    mockDenied(true)
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.findAll('.pt-walk')).toHaveLength(0)
  })

  it('覆盖洞察带真实数字与数据来源，并标明这是运营口径', async () => {
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.find('.map-tool--layers').trigger('click')

    const card = wrapper.find('.coverage')
    expect(card.exists()).toBe(true)
    expect(card.text()).toContain('3.89 km²')
    expect(card.text()).toContain('77.8%')
    expect(card.text()).toContain('103.758–103.763')
    expect(card.text()).toContain('高德千舆')
    expect(card.find('.coverage__scope').text()).toContain('不影响正常投放')
  })

  it('地图浮动按钮可以直接重新定位，不必靠下拉刷新', async () => {
    const wrapper = mountPage()
    await flushPromises()
    const before = locateWithReason.mock.calls.length
    await wrapper.find('.map-tool').trigger('click')
    await flushPromises()
    expect(locateWithReason.mock.calls.length).toBeGreaterThan(before)
  })

  it('给地图注入气泡文案：距离 + 步行估算 + 状态 + 营业时间（点 marker 才有东西出现）', async () => {
    const wrapper = mountPage()
    await flushPromises()
    const meta = wrapper.findComponent({ name: 'PointMap' }).props('popupMeta')
    expect(typeof meta).toBe('function')
    expect(meta(POINTS[0])).toEqual(['320 m', '步行约 5 分钟', '营业中', '营业 07:30-21:30'])
    // 没定位时不能编距离，也不能编步行时长（空项被丢掉，不留空行）
    const offline = meta({ ...POINTS[0], distance_m: null })
    expect(offline[0]).toBe('—')
    expect(offline).not.toContain('')
    expect(offline.some((line) => line.includes('步行'))).toBe(false)
  })

  it('气泡补齐材质与清运时间（R14 FE-9）：未登记的项不出现', async () => {
    const wrapper = mountPage()
    await flushPromises()
    const meta = wrapper.findComponent({ name: 'PointMap' }).props('popupMeta')

    const rich = meta({ ...POINTS[0], accepted_materials: 'PET,HDPE', cleared_days_ago: 1 })
    expect(rich).toContain('收 PET · HDPE')
    expect(rich).toContain('1 天前清运')

    // 今天清运过就直说今天，不写「0 天前」
    const today = meta({ ...POINTS[0], cleared_days_ago: 0 })
    expect(today).toContain('今天已清运')
    expect(today.join(' ')).not.toContain('0 天前')

    const stale = meta({ ...POINTS[0], accepted_materials: '', cleared_days_ago: 6 })
    expect(stale).toContain('6 天未清运')
    expect(stale.some((line) => line.startsWith('收 '))).toBe(false)
  })
})

describe('MapNearby - 最近点摘要（PRD 4.2 线框）', () => {
  it('深色徽标写清「哪个点 · 多远」，只给距离等于让用户自己去列表里配对', async () => {
    mockLocated()
    const wrapper = mountPage()
    await flushPromises()

    const pill = wrapper.find('.map-pill.dark')
    expect(pill.text()).toContain('兰工坪校区东门回收点')
    expect(pill.text()).toContain('320 m')
  })

  it('卡片带库存摘要（现存 / 日处理能力）', async () => {
    mockLocated()
    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.find('.pt-stock').text()).toContain('12/120 kg')
  })

  it('没有定位时不编点名与距离：徽标不出现，交给顶部提示解释原因', async () => {
    mockDenied(true)
    const wrapper = mountPage()
    await flushPromises()

    // 「最近 —」是纯噪声：既没点名也没距离，还占掉地图一块；
    // 无定位时顶部 geo-tip 已经在教用户开权限，徽标直接不渲染。
    expect(wrapper.find('.map-pill.dark').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('兰工坪校区东门回收点 ·')
  })
})

describe('MapNearby - 实时可交投能力（R14 FE-9）', () => {
  beforeEach(mockLocated)

  it('卡片写清「收什么材质」与「上次清运」，回答了用户真正的顾虑', async () => {
    getNearby.mockResolvedValue({
      origin: { lat: 36.054, lng: 103.777 },
      points: [
        { ...POINTS[0], accepted_materials: 'PET,HDPE,PP', cleared_days_ago: 1 },
        { ...POINTS[1], accepted_materials: 'PET,PP', cleared_days_ago: 6 },
      ],
      count: 2,
    })
    const wrapper = mountPage()
    await flushPromises()

    const subs = wrapper.findAll('.pt-sub')
    expect(subs).toHaveLength(2)
    expect(subs[0].text()).toContain('收 PET · HDPE · PP')
    expect(subs[0].text()).toContain('1 天前清运')
    expect(subs[1].text()).toContain('收 PET · PP')
    expect(subs[1].text()).toContain('6 天未清运')
  })

  it('今天清运过写「今天已清运」，不出现「0 天前」这种机翻文案', async () => {
    getNearby.mockResolvedValue({
      origin: { lat: 36.054, lng: 103.777 },
      points: [{ ...POINTS[0], cleared_days_ago: 0 }],
      count: 1,
    })
    const wrapper = mountPage()
    await flushPromises()

    const sub = wrapper.find('.pt-sub').text()
    expect(sub).toContain('今天已清运')
    expect(sub).not.toContain('0 天前')
  })

  it('超过阈值才把清运时间升为告警样式（不制造虚假紧迫感）', async () => {
    getNearby.mockResolvedValue({
      origin: { lat: 36.054, lng: 103.777 },
      points: [
        { ...POINTS[0], cleared_days_ago: 2 },
        { ...POINTS[1], cleared_days_ago: 3 },
      ],
      count: 2,
    })
    const wrapper = mountPage()
    await flushPromises()

    const clears = wrapper.findAll('.pt-clear')
    expect(clears).toHaveLength(2)
    expect(clears[0].classes()).not.toContain('is-stale')
    expect(clears[1].classes()).toContain('is-stale')
  })

  it('未登记材质/清运时间时不渲染这两项，也不编造文案（第二行只留「复制地址」）', async () => {
    const wrapper = mountPage()
    await flushPromises()

    const sub = wrapper.find('.pt-sub')
    expect(sub.exists()).toBe(true) // 有地址 → 复制入口仍在
    expect(sub.find('.pt-material').exists()).toBe(false)
    expect(sub.find('.pt-clear').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('天前清运')
    expect(wrapper.text()).not.toContain('天未清运')
  })
})

describe('MapNearby - 复制地址（P2 弱网降级）', () => {
  beforeEach(mockLocated)

  it('每张卡片都给「复制地址」——底图挂了也能把地址带走', async () => {
    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.findAll('.pt-copy')).toHaveLength(2)
  })

  it('点击复制该点地址，成功时提示已复制', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('navigator', { clipboard: { writeText } })
    const wrapper = mountPage()
    await flushPromises()

    await wrapper.find('.pt-copy').trigger('click')
    await flushPromises()

    expect(writeText).toHaveBeenCalledWith('兰州市七里河区兰工坪校区东门')
    expect(showToast).toHaveBeenCalledWith('地址已复制')
    vi.unstubAllGlobals()
  })

  it('复制失败时如实提示，不让用户以为成功', async () => {
    vi.stubGlobal('navigator', {})
    document.execCommand = vi.fn().mockReturnValue(false)
    const wrapper = mountPage()
    await flushPromises()

    await wrapper.find('.pt-copy').trigger('click')
    await flushPromises()

    expect(showToast).toHaveBeenCalledWith('复制失败，请长按地址选中复制')
    vi.unstubAllGlobals()
  })
})

describe('MapNearby - [去投放] CTA（PRD 4.2 线框）', () => {
  let push

  beforeEach(() => {
    push = vi.fn()
    useRouter.mockReturnValue({ push, replace: vi.fn(), go: vi.fn() })
    mockLocated()
  })

  it('只在真的能接收的点上给 CTA（停用或当日容量已满不给）', async () => {
    getNearby.mockResolvedValue({
      origin: { lat: 36.054, lng: 103.777 },
      points: [
        POINTS[0],
        { ...POINTS[1], current_stock_kg: 80 },
        { ...POINTS[1], id: 3, name: '停用点', status: 'INACTIVE' },
      ],
      count: 3,
    })
    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.findAll('.pt-go')).toHaveLength(1)
    expect(wrapper.find('.pt-go').text()).toContain('去投放')
  })

  it('点击后带着点位坐标进 AI 回收流程（派单落回这个点，而不是只跳个页面）', async () => {
    const wrapper = mountPage()
    await flushPromises()

    await wrapper.find('.pt-go').trigger('click')

    expect(push).toHaveBeenCalledTimes(1)
    expect(push).toHaveBeenCalledWith({
      path: '/ai',
      query: {
        point: '1',
        lat: '36.054778',
        lng: '103.777496',
        name: '兰工坪校区东门回收点',
      },
    })
  })
})

describe('MapNearby - 未登录（点位接口 401）', () => {
  const unauthorized = () => {
    const e = new Error('request failed')
    e.response = { status: 401, data: null }
    return e
  }

  beforeEach(() => {
    mockLocated()
    useRouter.mockReturnValue({ push: vi.fn(), replace: vi.fn(), go: vi.fn() })
  })

  it('401 走「登录后查看」，而不是整页加载失败 + 无限重试', async () => {
    getNearby.mockRejectedValue(unauthorized())
    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.text()).toContain('附近回收点需要登录后查看')
    // 不能同时出现「加载失败」或「附近暂无回收点」——那两个都会把人带向错误结论
    expect(wrapper.text()).not.toContain('加载失败')
    expect(wrapper.text()).not.toContain('附近暂无回收点')
  })

  it('点「登录后查看」带着 redirect 去登录页，登录后能回到本页', async () => {
    const push = vi.fn()
    useRouter.mockReturnValue({ push, replace: vi.fn(), go: vi.fn() })
    getNearby.mockRejectedValue(unauthorized())
    const wrapper = mountPage()
    await flushPromises()

    // vant 在本文件被 mock，van-button 渲染成同名自定义元素，按标签取
    await wrapper.find('.login-hint van-button').trigger('click')

    expect(push).toHaveBeenCalledWith({ path: '/login', query: { redirect: '/map-nearby' } })
  })

  it('登录后拿到数据就把登录提示收起来（不残留误导）', async () => {
    // 首屏会连发两次（无坐标 → 有坐标），所以这里不能用 *Once*
    getNearby.mockRejectedValue(unauthorized())
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('.login-hint').exists()).toBe(true)

    getNearby.mockResolvedValue({
      origin: { lat: 36.054, lng: 103.777 },
      points: POINTS,
      count: 2,
    })
    // 下拉刷新走组件事件（stub 会把 @refresh 透传到根元素）
    await wrapper.find('van-pull-refresh').trigger('refresh')
    await flushPromises()

    expect(wrapper.find('.login-hint').exists()).toBe(false)
    expect(wrapper.findAll('.pt-card')).toHaveLength(2)
  })
})

describe('MapNearby - 首屏不依赖定位', () => {
  it('定位迟迟不返回时，列表已经先出来（打开 ≤1s 的前提）', async () => {
    // 模拟浏览器权限框悬着不动：定位永远 pending
    locateWithReason.mockReturnValue(new Promise(() => {}))
    getNearby.mockResolvedValue({ origin: null, points: POINTS, count: 2 })

    const wrapper = mountPage()
    await flushPromises()

    // 列表先到：卡片与「共 2 处」都在
    expect(wrapper.findAll('.pt-card')).toHaveLength(2)
    expect(wrapper.text()).toContain('共 2 处')
    // 状态上仍标着「正在定位」，没有谎称已完成
    expect(wrapper.find('.locating').exists()).toBe(true)
    // 第一次请求不带坐标，不编造距离
    expect(getNearby).toHaveBeenCalledWith(null, null, 20)
  })

  it('定位回来后补一次带坐标的请求，距离与最近点跟着更新', async () => {
    mockLocated()
    mountPage()
    await flushPromises()

    expect(getNearby).toHaveBeenNthCalledWith(1, null, null, 20)
    expect(getNearby).toHaveBeenNthCalledWith(2, 36.054, 103.777, 20)
  })
})


describe('MapNearby - 点位就绪埋点', () => {
  // 用真实 User Timing 断言（不去 spy performance.mark：jsdom 里它是只读的，
  // 赋值会静默失败，spy 收不到调用，测试会给出「功能没打点」的假结论）
  function marksOf(name) {
    return performance.getEntriesByName(name).map((e) => ({ name: e.name, detail: e.detail || null }))
  }

  it('首屏点位到位后打一次 sl:map-points-ready，带点位条数', async () => {
    performance.clearMarks('sl:map-points-ready')
    mockLocated()
    mountPage()
    await flushPromises()

    const hit = marksOf('sl:map-points-ready')
    expect(hit).toHaveLength(1)
    expect(hit[0].detail).toEqual({ points: 2 })
  })

  it('定位后的补请求不覆盖首屏那条埋点', async () => {
    performance.clearMarks('sl:map-points-ready')
    mockLocated()
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.vm.$nextTick()
    await flushPromises()

    expect(marksOf('sl:map-points-ready')).toHaveLength(1)
  })
})