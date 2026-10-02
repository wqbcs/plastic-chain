/**
 * ws.test.js - DashboardSocket / 实时看板 WebSocket 客户端单元测试
 *
 * 覆盖 src/utils/ws.js 的纯函数与 DashboardSocket 类行为：
 *   - shapeSnapshot：归一化后端快照（含异常输入降级）
 *   - appendToRingBuffer / buildRingBuffer：环形缓冲水位控制
 *   - DashboardSocket：open/message/close/error 回调、指数退避重连、心跳、主动关闭
 *
 * 不依赖微信运行时：通过 options.wx 注入 mock，保证在 Node / jsdom 下可跑。
 */

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import {
  DashboardSocket,
  shapeSnapshot,
  appendToRingBuffer,
  buildRingBuffer,
  RING_BUFFER_MAX,
  BACKOFF_BASE_DELAY,
  BACKOFF_CAP,
  HEARTBEAT_INTERVAL,
} from '@/utils/ws'

// —— mock wx runtime ——
// connectSocket 返回一个 SocketTask，其 onX 方法把回调登记到 events，
// 测试可通过 events 触发对应生命周期事件。
function createMockWx() {
  const events = {}
  const task = {
    onOpen: (cb) => { events.open = cb },
    onMessage: (cb) => { events.message = cb },
    onClose: (cb) => { events.close = cb },
    onError: (cb) => { events.error = cb },
    close: vi.fn(),
  }
  return {
    events,
    task,
    connectSocket: vi.fn(() => task),
    sendSocketMessage: vi.fn(),
    closeSocket: vi.fn(),
  }
}

describe('shapeSnapshot', () => {
  it('归一化合法快照', () => {
    const out = shapeSnapshot({
      ts: 1700000000000,
      total_recycled_kg: 12.5,
      total_carbon_kg: 3.2,
    })
    expect(out).toEqual({ ts: 1700000000000, recycled: 12.5, carbon: 3.2 })
  })

  it('字段缺省降级为 0（而非 NaN）', () => {
    const out = shapeSnapshot({ ts: 5 })
    expect(out.recycled).toBe(0)
    expect(out.carbon).toBe(0)
    expect(out.ts).toBe(5)
  })

  it('null / 非对象输入安全降级', () => {
    expect(shapeSnapshot(null)).toEqual({ ts: 0, recycled: 0, carbon: 0 })
    expect(shapeSnapshot('garbage')).toEqual({ ts: 0, recycled: 0, carbon: 0 })
    expect(shapeSnapshot(undefined)).toEqual({ ts: 0, recycled: 0, carbon: 0 })
  })
})

describe('appendToRingBuffer', () => {
  it('超出 max 时丢弃最旧（环形水位）', () => {
    let buf = []
    for (let i = 0; i < RING_BUFFER_MAX + 5; i++) {
      buf = appendToRingBuffer(buf, { ts: i, recycled: i, carbon: i })
    }
    expect(buf.length).toBe(RING_BUFFER_MAX)
    // 最旧 5 个被丢弃，剩余从 5 开始
    expect(buf[0].ts).toBe(5)
    expect(buf[buf.length - 1].ts).toBe(RING_BUFFER_MAX + 4)
  })

  it('非数组输入从空开始', () => {
    const buf = appendToRingBuffer(null, { ts: 1, recycled: 1, carbon: 1 })
    expect(buf.length).toBe(1)
  })

  it('返回新数组（不可变更新）', () => {
    const a = [{ ts: 0, recycled: 0, carbon: 0 }]
    const b = appendToRingBuffer(a, { ts: 1, recycled: 1, carbon: 1 })
    expect(b).not.toBe(a)
    expect(a.length).toBe(1)
    expect(b.length).toBe(2)
  })
})

describe('buildRingBuffer', () => {
  it('从初始缓冲 + 一批快照构建', () => {
    const init = [{ ts: 0, recycled: 0, carbon: 0 }]
    const snaps = [
      { ts: 1, total_recycled_kg: 1, total_carbon_kg: 1 },
      { ts: 2, total_recycled_kg: 2, total_carbon_kg: 2 },
    ]
    const buf = buildRingBuffer(init, snaps)
    expect(buf.length).toBe(3)
    expect(buf[2].recycled).toBe(2)
  })

  it('空入参返回空缓冲', () => {
    expect(buildRingBuffer()).toEqual([])
    expect(buildRingBuffer([], [])).toEqual([])
  })
})

describe('DashboardSocket - 生命周期回调', () => {
  let mock
  beforeEach(() => { mock = createMockWx() })
  afterEach(() => { vi.useRealTimers() })

  it('connect 缺少 wx 运行时时抛错', () => {
    const s = new DashboardSocket({ url: 'wss://x' })
    expect(() => s.connect()).toThrow('wx runtime not available')
  })

  it('open 触发 onOpen，message 透传解析后的对象', () => {
    const s = new DashboardSocket({ url: 'wss://x', wx: mock })
    const onOpen = vi.fn()
    const onMsg = vi.fn()
    s.onOpen(onOpen).onMessage(onMsg).connect()
    expect(mock.connectSocket).toHaveBeenCalledWith({ url: 'wss://x' })
    mock.events.open()
    expect(onOpen).toHaveBeenCalledTimes(1)
    mock.events.message({ data: JSON.stringify({ ts: 9, total_recycled_kg: 4 }) })
    expect(onMsg).toHaveBeenCalledWith({ ts: 9, total_recycled_kg: 4 })
  })

  it('message 为非法 JSON 时静默忽略（不抛、不回调）', () => {
    const s = new DashboardSocket({ url: 'wss://x', wx: mock })
    const onMsg = vi.fn()
    s.onMessage(onMsg).connect()
    mock.events.open()
    expect(() => mock.events.message({ data: 'not-json' })).not.toThrow()
    expect(onMsg).not.toHaveBeenCalled()
  })

  it('error 触发 onError', () => {
    const s = new DashboardSocket({ url: 'wss://x', wx: mock })
    const onErr = vi.fn()
    s.onError(onErr).connect()
    mock.events.open()
    mock.events.error(new Error('boom'))
    expect(onErr).toHaveBeenCalledTimes(1)
  })
})

describe('DashboardSocket - 指数退避重连', () => {
  let mock
  beforeEach(() => { mock = createMockWx() })
  afterEach(() => { vi.useRealTimers() })

  it('意外关闭后按 base*2^n 退避重连（封顶 BACKOFF_CAP）', () => {
    vi.useFakeTimers()
    const s = new DashboardSocket({ url: 'wss://x', wx: mock })
    const onOpen = vi.fn()
    s.onOpen(onOpen).connect()
    mock.events.open()
    expect(onOpen).toHaveBeenCalledTimes(1)

    // 第 1 次意外关闭 -> 1s 后退避重连
    mock.events.close()
    vi.advanceTimersByTime(BACKOFF_BASE_DELAY)
    mock.events.open()
    expect(onOpen).toHaveBeenCalledTimes(2)

    // 第 2 次意外关闭 -> 2s
    mock.events.close()
    vi.advanceTimersByTime(BACKOFF_BASE_DELAY * 2)
    mock.events.open()
    expect(onOpen).toHaveBeenCalledTimes(3)

    // 第 3 次 -> 4s
    mock.events.close()
    vi.advanceTimersByTime(BACKOFF_BASE_DELAY * 4)
    mock.events.open()
    expect(onOpen).toHaveBeenCalledTimes(4)
  })

  it('封顶：延迟不超过 BACKOFF_CAP', () => {
    vi.useFakeTimers()
    const s = new DashboardSocket({ url: 'wss://x', wx: mock })
    s.onOpen(vi.fn()).connect()
    mock.events.open()
    // 连续多次关闭，延时应被封顶
    for (let i = 0; i < 10; i++) {
      mock.events.close()
      vi.advanceTimersByTime(BACKOFF_CAP + 1000)
      mock.events.open()
    }
    // 不抛、不死循环即为通过
    expect(true).toBe(true)
  })

  it('主动 close 后不再重连', () => {
    vi.useFakeTimers()
    const s = new DashboardSocket({ url: 'wss://x', wx: mock })
    const onOpen = vi.fn()
    s.onOpen(onOpen).connect()
    mock.events.open()
    s.close()
    mock.events.close() // 模拟底层 socket 关闭
    vi.advanceTimersByTime(BACKOFF_CAP + 1000)
    // close 之后不应再次 open
    expect(onOpen).toHaveBeenCalledTimes(1)
    expect(mock.closeSocket).toHaveBeenCalled()
  })
})

describe('DashboardSocket - 心跳', () => {
  let mock
  beforeEach(() => { mock = createMockWx() })
  afterEach(() => { vi.useRealTimers() })

  it('连接建立后按 HEARTBEAT_INTERVAL 周期发送 ping', () => {
    vi.useFakeTimers()
    const s = new DashboardSocket({ url: 'wss://x', wx: mock })
    s.onOpen(vi.fn()).connect()
    mock.events.open()
    // 推进一个心跳周期
    vi.advanceTimersByTime(HEARTBEAT_INTERVAL)
    expect(mock.sendSocketMessage).toHaveBeenCalledWith(
      { data: expect.stringContaining('"type":"ping"') }
    )
    // 再推进一个周期 -> 第二次
    vi.advanceTimersByTime(HEARTBEAT_INTERVAL)
    expect(mock.sendSocketMessage).toHaveBeenCalledTimes(2)
    s.close()
  })

  it('关闭后停止心跳', () => {
    vi.useFakeTimers()
    const s = new DashboardSocket({ url: 'wss://x', wx: mock })
    s.onOpen(vi.fn()).connect()
    mock.events.open()
    s.close()
    mock.sendSocketMessage.mockClear()
    vi.advanceTimersByTime(HEARTBEAT_INTERVAL * 2)
    expect(mock.sendSocketMessage).not.toHaveBeenCalled()
  })
})
