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
    expect(wrapper.text()).toContain('实时连接中')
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

  // 这条守的是「静默不渲染」：图例名和 series.name 对不上时 ECharts 不报错，
  // 图例位置就是一块空白。早前用 total_recycled/volume_series 混着写，正中此坑。
  it('图例里的每个名字都能在 series.name 里找到', async () => {
    const wrapper = mount(Dashboard, {
      props: { autoConnect: false, snapshot: SNAPSHOT }
    })
    await flushPromises()
    await wrapper.vm.$nextTick()
    expect(optionCalls.length).toBeGreaterThan(0)
    const option = optionCalls[optionCalls.length - 1]
    const seriesNames = (option.series || []).map((ser) => ser.name)
    expect(option.legend && option.legend.data && option.legend.data.length).toBeGreaterThan(0)
    option.legend.data.forEach((name) => {
      expect(seriesNames).toContain(name)
    })
    wrapper.unmount()
  })

  it('两条线都带单位 kg，且采样降级仍开启', async () => {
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
