/**
 * ws2.test.js - 浏览器 WebSocket 实时通道单元测试
 * 覆盖 src/utils/ws.js 新增的 RealtimeSocket / LeaderboardSocket / NotifySocket 及纯函数：
 *   - parseRealtimeMessage：容错解析
 *   - shapeLeaderboardSnapshot / shapeNotificationEvent：归一化
 *   - RealtimeSocket：open/message/close/error 回调、指数退避重连、心跳、主动关闭
 *
 * 不依赖真实 WebSocket：通过 options.WebSocket 注入 MockWebSocket。
 */
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import {
  RealtimeSocket,
  LeaderboardSocket,
  NotifySocket,
  parseRealtimeMessage,
  shapeLeaderboardSnapshot,
  shapeNotificationEvent,
  NOTIFY_ROOM_USER,
  NOTIFY_ROOM_BOARD,
  BACKOFF_BASE_DELAY,
  BACKOFF_CAP,
  HEARTBEAT_INTERVAL,
} from '@/utils/ws'

// —— Mock WebSocket ——
class MockWebSocket {
  constructor(url) {
    this.url = url
    this.readyState = 0
    this.sent = []
    MockWebSocket.last = this
    // 同步登记处理器引用，测试可手动触发
    this._handlers = {}
  }
  // 测试触发
  _fire(type, payload) {
    const h = this['on' + type]
    if (typeof h === 'function') h(payload)
  }
  set onopen(cb) {
    this._open = cb
  }
  get onopen() {
    return this._open
  }
  set onmessage(cb) {
    this._msg = cb
  }
  get onmessage() {
    return this._msg
  }
  set onclose(cb) {
    this._close = cb
  }
  get onclose() {
    return this._close
  }
  set onerror(cb) {
    this._err = cb
  }
  get onerror() {
    return this._err
  }
  send(data) {
    this.sent.push(data)
  }
  close() {
    this.readyState = 3
  }
}

describe('实时消息解析 / 归一化（纯函数）', () => {
  it('parseRealtimeMessage 容错解析字符串 / 对象 / 非法', () => {
    expect(parseRealtimeMessage('{"a":1}')).toEqual({ a: 1 })
    expect(parseRealtimeMessage({ a: 1 })).toEqual({ a: 1 })
    expect(parseRealtimeMessage('bad')).toBeNull()
    expect(parseRealtimeMessage(null)).toBeNull()
  })

  it('shapeLeaderboardSnapshot 缺省降级', () => {
    const s = shapeLeaderboardSnapshot(null)
    expect(s.type).toBe('leaderboard_snapshot')
    expect(s.frozen).toBe(false)
    expect(s.teams).toEqual([])
    expect(s.personal).toEqual([])
  })

  it('shapeLeaderboardSnapshot 映射 snake_case / camelCase 字段', () => {
    const s = shapeLeaderboardSnapshot({
      type: 'leaderboard_snapshot',
      ts: 100,
      scope: 'team',
      metric: 'points',
      frozen: true,
      freeze_label: '已封榜',
      freeze_countdown_sec: 30,
      total_carbon_kg: 12.5,
      participants: 9,
      teams: [{ id: 1 }],
      personal: [{ rank: 2 }],
    })
    expect(s.scope).toBe('team')
    expect(s.freezeLabel).toBe('已封榜')
    expect(s.freezeCountdownSec).toBe(30)
    expect(s.totalCarbonKg).toBe(12.5)
    expect(s.participants).toBe(9)
    expect(s.teams).toEqual([{ id: 1 }])
  })

  it('shapeNotificationEvent 归一化', () => {
    const e = shapeNotificationEvent({ type: 'notification', ts: 5, data: { id: 9 } })
    expect(e.type).toBe('notification')
    expect(e.data).toEqual({ id: 9 })
    expect(shapeNotificationEvent(null).data).toBeNull()
  })

  it('房间名常量', () => {
    expect(NOTIFY_ROOM_USER(7)).toBe('user:7')
    expect(NOTIFY_ROOM_BOARD).toBe('board:live')
  })
})

describe('RealtimeSocket - 生命周期回调', () => {
  let mockWs
  beforeEach(() => {
    mockWs = null
    MockWebSocket.last = null
  })
  afterEach(() => vi.useRealTimers())

  it('connect 缺少 WebSocket 运行时时抛错', () => {
    const origWS = globalThis.WebSocket
    // jsdom 下可能已存在全局 WebSocket；临时移除以模拟「无运行时」
    globalThis.WebSocket = undefined
    try {
      const s = new RealtimeSocket({ url: 'wss://x' })
      expect(() => s.connect()).toThrow('WebSocket runtime not available')
    } finally {
      globalThis.WebSocket = origWS
    }
  })

  it('open 触发 onOpen，message 经 shape 后透传', () => {
    const s = new RealtimeSocket({ url: 'wss://x', WebSocket: MockWebSocket })
    const onOpen = vi.fn()
    const onMsg = vi.fn()
    s.onOpen(onOpen).onMessage(onMsg).connect()
    expect(MockWebSocket.last.url).toBe('wss://x')
    MockWebSocket.last._fire('open')
    expect(onOpen).toHaveBeenCalledTimes(1)
    MockWebSocket.last._fire('message', { data: JSON.stringify({ hello: 'world' }) })
    expect(onMsg).toHaveBeenCalledWith({ hello: 'world' })
  })

  it('非法 JSON 消息静默忽略', () => {
    const s = new RealtimeSocket({ url: 'wss://x', WebSocket: MockWebSocket })
    const onMsg = vi.fn()
    s.onMessage(onMsg).connect()
    MockWebSocket.last._fire('open')
    expect(() => MockWebSocket.last._fire('message', { data: 'not-json' })).not.toThrow()
    expect(onMsg).not.toHaveBeenCalled()
  })

  it('error 触发 onError', () => {
    const s = new RealtimeSocket({ url: 'wss://x', WebSocket: MockWebSocket })
    const onErr = vi.fn()
    s.onError(onErr).connect()
    MockWebSocket.last._fire('open')
    MockWebSocket.last._fire('error', new Error('boom'))
    expect(onErr).toHaveBeenCalledTimes(1)
  })
})

describe('RealtimeSocket - 重连与心跳', () => {
  afterEach(() => vi.useRealTimers())

  it('意外关闭后指数退避重连', () => {
    vi.useFakeTimers()
    const s = new RealtimeSocket({ url: 'wss://x', WebSocket: MockWebSocket })
    const onOpen = vi.fn()
    s.onOpen(onOpen).connect()
    MockWebSocket.last._fire('open')
    expect(onOpen).toHaveBeenCalledTimes(1)

    MockWebSocket.last._fire('close')
    vi.advanceTimersByTime(BACKOFF_BASE_DELAY)
    MockWebSocket.last._fire('open')
    expect(onOpen).toHaveBeenCalledTimes(2)

    MockWebSocket.last._fire('close')
    vi.advanceTimersByTime(BACKOFF_BASE_DELAY * 2)
    MockWebSocket.last._fire('open')
    expect(onOpen).toHaveBeenCalledTimes(3)
  })

  it('主动 close 后不再重连', () => {
    vi.useFakeTimers()
    const s = new RealtimeSocket({ url: 'wss://x', WebSocket: MockWebSocket })
    const onOpen = vi.fn()
    s.onOpen(onOpen).connect()
    MockWebSocket.last._fire('open')
    s.close()
    MockWebSocket.last._fire('close')
    vi.advanceTimersByTime(BACKOFF_CAP + 1000)
    expect(onOpen).toHaveBeenCalledTimes(1)
  })

  it('连接建立后按心跳周期发送 ping', () => {
    vi.useFakeTimers()
    const s = new RealtimeSocket({ url: 'wss://x', WebSocket: MockWebSocket })
    s.onOpen(vi.fn()).connect()
    MockWebSocket.last._fire('open')
    vi.advanceTimersByTime(HEARTBEAT_INTERVAL)
    const ws = MockWebSocket.last
    expect(ws.sent.some((d) => d.includes('"type":"ping"'))).toBe(true)
    s.close()
  })
})

describe('LeaderboardSocket / NotifySocket 子类', () => {
  it('LeaderboardSocket 对消息应用 shapeLeaderboardSnapshot', () => {
    const s = new LeaderboardSocket({ url: 'wss://x', WebSocket: MockWebSocket })
    const onMsg = vi.fn()
    s.onMessage(onMsg).connect()
    MockWebSocket.last._fire('open')
    MockWebSocket.last._fire('message', { data: JSON.stringify({ ts: 1, scope: 'all' }) })
    const got = onMsg.mock.calls[0][0]
    expect(got.type).toBe('leaderboard_snapshot')
    expect(got.scope).toBe('all')
  })

  it('NotifySocket 对消息应用 shapeNotificationEvent', () => {
    const s = new NotifySocket({ url: 'wss://x', WebSocket: MockWebSocket })
    const onMsg = vi.fn()
    s.onMessage(onMsg).connect()
    MockWebSocket.last._fire('open')
    MockWebSocket.last._fire('message', { data: JSON.stringify({ type: 'notification', ts: 2, data: { id: 5 } }) })
    const got = onMsg.mock.calls[0][0]
    expect(got.type).toBe('notification')
    expect(got.data).toEqual({ id: 5 })
  })
})
