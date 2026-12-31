/**
 * Dashboard.test.js - src/pages/Dashboard.vue 渲染测试
 *   - 通过 props.snapshot 注入快照，验证 6 张指标卡 + 回收点排行渲染
 *   - 通过 mock 全局 wx 验证实时 WS 接入后指标更新 + ECharts 初始化
 *   - 错误态通过 ErrorBoundary（复用 P4）由资源 error 驱动，见 onRetry 重连
 *
 * echarts 在 jsdom 中无法真实初始化，统一 mock。
 */
import { mount, flushPromises } from '@vue/test-utils'
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'

// Dashboard.vue setup 调用 useI18nStore()：无 active pinia 会在挂载期抛错。
// 与 a11ySettings.test.js 同款模式——setActivePinia 使组件在无 app 级 pinia 时回退到它。
beforeEach(() => {
  setActivePinia(createPinia())
})

// 组件走的是按需入口 @/utils/echartsCore，mock 'echarts' 拦不到它 —— 这里跟着换。
// initCalls / optionCalls 用 vi.hoisted 暴露出来：mock 工厂会被提升到文件顶部，普通变量在那里还不存在。
const initCalls = vi.hoisted(() => [])
const optionCalls = vi.hoisted(() => [])
vi.mock('@/utils/echartsCore', () => ({
  // 用普通函数而非 vi.fn，避免 setup.js 的 vi.clearAllMocks 清除实现导致 init() 返回 undefined
  default: {
    init: (el, theme, opts) => {
      initCalls.push({ el, opts })
      return {
        setOption: (option) => { optionCalls.push(option) },
        resize: () => {},
        dispose: () => {}
      }
    }
  }
}))

import Dashboard from '@/pages/Dashboard.vue'

const SNAPSHOT = {
  type: 'snapshot',
  ts: 1700000000000,
  total_recycled_kg: 12345.6,
  total_carbon_kg: 6789.1,
  active_points: 12,
  today_orders: 34,
  total_users: 567,
  points_circulated: 89012,
  // 图现在画的是后端 snapshot 里的 month_series（近 12 个月北极星），
  // 不是把累计值连成一条直线：累计值单调递增，折线天然水平，没有信息量。
  month_label: '2026-12',
  // 第一个「有已核验记录」的月份：图上 1-6 月的空柱要解释成「还没开始」
  series_started_month: '2026-07',
  // 演示数据：生产环境为 0（不渲染说明行），dev 库里确实混着造数单
  excluded_demo_orders: 18,
  excluded_demo_kg: 24.3,
  month_series: [
    { month: '2026-01', kg: 0 },
    { month: '2026-02', kg: 0 },
    { month: '2026-03', kg: 1.5 },
    { month: '2026-04', kg: 0 },
    { month: '2026-05', kg: 2.25 },
    { month: '2026-06', kg: 3 },
    { month: '2026-07', kg: 4.5 },
    { month: '2026-08', kg: 6 },
    { month: '2026-09', kg: 7.5 },
    { month: '2026-10', kg: 9 },
    { month: '2026-11', kg: 12 },
    { month: '2026-12', kg: 24.15 },
  ],
  recovery_points: [
    { id: 1, name: 'A点', stock_kg: 500 },
    { id: 2, name: 'B点', stock_kg: 300 },
    { id: 3, name: 'C点', stock_kg: 800 }
  ]
}

describe('Dashboard.vue - 指标卡 / 排行（props.snapshot，无 WS）', () => {
  beforeEach(() => {
    global.wx = undefined
  })
  afterEach(() => {
    delete global.wx
  })

  it('传入 snapshot 时渲染 6 张核心指标卡', () => {
    const wrapper = mount(Dashboard, { props: { autoConnect: false, snapshot: SNAPSHOT } })
    const text = wrapper.text()
    expect(text).toContain('累计回收')
    expect(text).toContain('12,345.6')
    expect(text).toContain('累计碳减排')
    expect(text).toContain('活跃回收点')
    expect(text).toContain('今日订单')
    expect(text).toContain('注册用户')
    expect(text).toContain('流通积分')
  })

  it('回收点排行按库存降序渲染', () => {
    const wrapper = mount(Dashboard, { props: { autoConnect: false, snapshot: SNAPSHOT } })
    const names = wrapper.findAll('.rank-name').map((e) => e.text())
    expect(names).toEqual(['C点', 'A点', 'B点'])
  })

  it('无数据时显示空态而非崩溃', () => {
    const wrapper = mount(Dashboard, { props: { autoConnect: false, snapshot: null } })
    expect(wrapper.find('.dashboard-page').exists()).toBe(true)
  })

  it('画布占位元素存在（canvas type=2d）', () => {
    const wrapper = mount(Dashboard, { props: { autoConnect: false, snapshot: SNAPSHOT } })
    expect(wrapper.find('canvas#dashboard-chart').exists()).toBe(true)
  })
})

describe('Dashboard.vue - 实时接入（mock wx 运行时）', () => {
  let task
  beforeEach(() => {
    task = {
      _h: {},
      onOpen(fn) {
        this._h.open = fn
      },
      onMessage(fn) {
        this._h.message = fn
      },
      onClose(fn) {
        this._h.close = fn
      },
      onError(fn) {
        this._h.error = fn
      },
      close() {},
      send() {}
    }
    global.wx = {
      connectSocket: vi.fn(() => task),
      createSelectorQuery: vi.fn(() => ({
        select: vi.fn(() => ({
          fields: vi.fn(() => ({
            exec: vi.fn((cb) =>
              cb([{ node: { getContext: () => ({}) }, width: 300, height: 200 }])
            )
          }))
        }))
      })),
      getWindowInfo: vi.fn(() => ({ pixelRatio: 2 })),
      sendSocketMessage: vi.fn(),
      closeSocket: vi.fn()
    }
  })
  afterEach(() => {
    delete global.wx
    vi.clearAllMocks()
  })

  it('ECharts 在 onMounted 完成 canvas type=2d 初始化', async () => {
    mount(Dashboard, { props: { autoConnect: false } })
    // echarts 走运行时动态 import（不再静态挂到首屏包），初始化因此晚一个微任务
    await flushPromises()
    expect(global.wx.createSelectorQuery).toHaveBeenCalled()
  })

  it('收到 WS 消息后更新指标卡并进入实时连接态', async () => {
    const wrapper = mount(Dashboard, { props: { autoConnect: true } })
    const snap = {
      type: 'snapshot',
      ts: 1,
      total_recycled_kg: 100,
      total_carbon_kg: 50,
      active_points: 3,
      today_orders: 7,
      total_users: 9,
      points_circulated: 42,
      recovery_points: []
    }
    task._h.message({ data: JSON.stringify(snap) })
    await flushPromises()
    await wrapper.vm.$nextTick()
    expect(wrapper.text()).toContain('100')
    // 收到帧就意味着已连接。这里以前断言的是「实时连接中」——
    // 那正是 bug 本身：数据在刷，状态条还说自己在连。
    expect(wrapper.text()).toContain('实时已连接')
  })

  it('onRetry 关闭旧连接并重新建立 WS', async () => {
    const wrapper = mount(Dashboard, { props: { autoConnect: true } })
    const before = global.wx.connectSocket.mock.calls.length
    await wrapper.vm.onRetry()
    expect(global.wx.connectSocket.mock.calls.length).toBeGreaterThan(before)
  })
})

/* ------------------------------------------------------------------ */
describe('Dashboard.vue - H5 也要出图', () => {
  beforeEach(() => {
    initCalls.length = 0
    delete global.wx // 关键：没有 wx 就是浏览器运行时
  })

  it('没有 wx 时依然初始化图表，并且拿到的是页面里那个 canvas', async () => {
    const wrapper = mount(Dashboard, { props: { autoConnect: false } })
    await flushPromises()

    // 早前这里第一行就 return，浏览器里只剩一块空白画布：所以「被调用过」本身就是回归点
    expect(initCalls.length).toBe(1)
    const el = initCalls[0].el
    expect(el).toBeTruthy()
    expect(el.id).toBe('dashboard-chart')
    // 尺寸要有兜底：jsdom 里 clientWidth 恒为 0，不能因此把图画成 0×0
    expect(initCalls[0].opts.width).toBeGreaterThan(0)
    expect(initCalls[0].opts.height).toBeGreaterThan(0)
    wrapper.unmount()
  })

  it('卸载时摘掉 window.resize 监听（不然路由来回切会越挂越多）', async () => {
    const remove = vi.spyOn(window, 'removeEventListener')
    const wrapper = mount(Dashboard, { props: { autoConnect: false } })
    await flushPromises()
    wrapper.unmount()
    expect(remove).toHaveBeenCalledWith('resize', expect.any(Function))
    remove.mockRestore()
  })
})

/* ------------------------------------------------------------------ */
describe('Dashboard.vue - 图表配置自洽', () => {
  beforeEach(() => {
    optionCalls.length = 0
    delete global.wx
  })

  it('画的是月度柱状图，用的是 snapshot 里的 month_series', async () => {
    const wrapper = mount(Dashboard, {
      props: { autoConnect: false, snapshot: SNAPSHOT }
    })
    await flushPromises()
    await wrapper.vm.$nextTick()
    expect(optionCalls.length).toBeGreaterThan(0)
    const option = optionCalls[optionCalls.length - 1]
    expect(option.series).toHaveLength(1)
    expect(option.series[0].type).toBe('bar')
    expect(option.series[0].data).toHaveLength(SNAPSHOT.month_series.length)
    // x 轴是月份刻度（1月…12月），不是 00:16:22 这类时间戳
    expect(option.xAxis.data).toContain('1月')
    expect(option.xAxis.data).toContain('12月')
    wrapper.unmount()
  })

  it('当月那根柱子用实色，其余月份淡色（一眼看出「现在」）', async () => {
    const wrapper = mount(Dashboard, {
      props: { autoConnect: false, snapshot: SNAPSHOT }
    })
    await flushPromises()
    await wrapper.vm.$nextTick()
    const option = optionCalls[optionCalls.length - 1]
    const bars = option.series[0].data
    const last = bars[bars.length - 1]
    const prev = bars[bars.length - 2]
    // 数据结构是 { value, itemStyle }：当月实色，历史月半透明
    expect(last.value).toBe(24.15)
    expect(last.itemStyle.color).not.toBe(prev.itemStyle.color)
    wrapper.unmount()
  })

  // 这条守的是「静默不渲染」：图例名和 series.name 对不上时 ECharts 不报错，
  // 图例位置就是一块空白。单系列现在不画图例，但只要有 legend 就必须自洽。
  it('若有图例，每个名字都必须能在 series.name 里找到', async () => {
    const wrapper = mount(Dashboard, {
      props: { autoConnect: false, snapshot: SNAPSHOT }
    })
    await flushPromises()
    await wrapper.vm.$nextTick()
    const option = optionCalls[optionCalls.length - 1]
    const seriesNames = (option.series || []).map((ser) => ser.name)
    const legendData = (option.legend && option.legend.data) || []
    legendData.forEach((name) => expect(seriesNames).toContain(name))
    wrapper.unmount()
  })

  it('系列名带单位 kg，且关掉动画', async () => {
    const wrapper = mount(Dashboard, {
      props: { autoConnect: false, snapshot: SNAPSHOT }
    })
    await flushPromises()
    await wrapper.vm.$nextTick()
    const option = optionCalls[optionCalls.length - 1]
    expect(option.animation).toBe(false)
    option.series.forEach((ser) => expect(ser.name).toMatch(/\(kg\)$/))
    wrapper.unmount()
  })
})

/* ------------------------------------------------------------------ */
/* ------------------------------------------------------------------ */
describe('Dashboard.vue - 空白月份的解释', () => {
  beforeEach(() => {
    delete global.wx
  })

  // 1-6 月是 0，看上去像「那半年没回收」；实际是平台 7 月才开始。
  // 后端专门下发 series_started_month 就是为这件事，前端不能装作没看见。
  it('窗口早于平台开始月时，图上给出一句「此前尚未开始」的说明', async () => {
    const wrapper = mount(Dashboard, { props: { autoConnect: false, snapshot: SNAPSHOT } })
    await flushPromises()
    const note = wrapper.find('.chart-note')
    expect(note.exists()).toBe(true)
    expect(note.text()).toContain('2026')
    expect(note.text()).toContain('尚未开始')
    wrapper.unmount()
  })

  it('整张图都在运营期内时不啰嗦（没有注解）', async () => {
    const snap = {
      ...SNAPSHOT,
      series_started_month: '2026-01',
      month_series: SNAPSHOT.month_series
    }
    const wrapper = mount(Dashboard, { props: { autoConnect: false, snapshot: snap } })
    await flushPromises()
    // 只看「图表注解」：.chart-note 与演示数据说明共用类名，
    // 宽断言会把另一条说明也算进去，测试就变成了「只要有一行字就红」
    expect(wrapper.find('.chart-note:not(.excluded-note)').exists()).toBe(false)
    wrapper.unmount()
  })
})

describe('Dashboard.vue - 走势空态注解', () => {
  beforeEach(() => {
    delete global.wx
  })

  it('未下发 month_series 时给出空态注解，不留空白图', async () => {
    const snap = { ...SNAPSHOT, month_series: undefined, series_started_month: undefined }
    const wrapper = mount(Dashboard, { props: { autoConnect: false, snapshot: snap } })
    await flushPromises()
    expect(wrapper.text()).toContain('暂无走势数据')
    wrapper.unmount()
  })

  it('已有走势序列时不出现空态注解', async () => {
    const wrapper = mount(Dashboard, { props: { autoConnect: false, snapshot: SNAPSHOT } })
    await flushPromises()
    expect(wrapper.text()).not.toContain('暂无走势数据')
    wrapper.unmount()
  })
})

describe('Dashboard.vue - 演示数据说明', () => {
  beforeEach(() => {
    delete global.wx
  })

  // 北极星改成只算真实订单后，数字会比「含演示」小一截。
  // 屏幕上一个变小的数字、没有解释，评审第一反应是数据丢了。
  it('有演示数据时明说条数，且与图表注解互不干扰', async () => {
    const wrapper = mount(Dashboard, { props: { autoConnect: false, snapshot: SNAPSHOT } })
    await flushPromises()
    const excl = wrapper.find('.excluded-note')
    expect(excl.exists()).toBe(true)
    expect(excl.text()).toContain('18')
    // 图表注解仍在，两条各自独立：一个说月份，一个说演示数据
    const chart = wrapper.find('.chart-note:not(.excluded-note)')
    expect(chart.exists()).toBe(true)
    expect(chart.text()).toContain('尚未开始')
    wrapper.unmount()
  })

  it('没有演示数据时不啰嗦（生产环境的常态）', async () => {
    const snap = { ...SNAPSHOT, excluded_demo_orders: 0, excluded_demo_kg: 0 }
    const wrapper = mount(Dashboard, { props: { autoConnect: false, snapshot: snap } })
    await flushPromises()
    expect(wrapper.find('.excluded-note').exists()).toBe(false)
    wrapper.unmount()
  })
})

describe('Dashboard.vue - 库存条宽度', () => {
  beforeEach(() => {
    delete global.wx
  })

  // 早前 barWidth 对「有值就至少 4%」，于是 0 kg 的点位也画出一条小绿条：
  // 排行榜上一眼看去像是这里有库存，实际是空的。0 就该是 0。
  it('库存 0 / 缺失时宽度为 0%，不给「看得见」的最小值', async () => {
    const snap = {
      ...SNAPSHOT,
      recovery_points: [
        { id: 1, name: 'A', stock_kg: 100 },
        { id: 2, name: 'B', stock_kg: 0 },
        { id: 3, name: 'C', stock_kg: null }
      ]
    }
    const wrapper = mount(Dashboard, { props: { autoConnect: false, snapshot: snap } })
    await flushPromises()
    const styles = wrapper.findAll('.rank-bar-fill').map((e) => e.attributes('style') || '')
    expect(styles[0]).toContain('100%')
    expect(styles[1]).toContain('width: 0%')
    expect(styles[2]).toContain('width: 0%')
    wrapper.unmount()
  })
})
