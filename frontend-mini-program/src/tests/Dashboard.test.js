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

vi.mock('echarts', () => ({
  // 用普通函数而非 vi.fn，避免 setup.js 的 vi.clearAllMocks 清除实现导致 init() 返回 undefined
  init: () => ({ setOption: () => {}, resize: () => {}, dispose: () => {} })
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
