/**
 * ws.ts - 塑链小程序实时看板 / 实时通道 WebSocket 客户端
 *
 * 设计依据：docs/OPEN_SOURCE_RESEARCH.md §4 实时数据看板（性能与稳定性基线）
 *   - DashboardSocket 使用 wx.connectSocket（微信小程序原生 API）
 *   - RealtimeSocket 使用浏览器原生 WebSocket（C 端 H5 / 管理端 Web）
 *   - 指数退避重连：1s → 2s → 4s → … 封顶 30s，避免雪崩
 *   - 心跳：每 ~20s 发送 ping（服务端容忍静默客户端，故以 try/catch 包裹，安全 no-op）
 *   - 纯函数 shapeSnapshot / appendToRingBuffer / buildRingBuffer / parseRealtimeMessage /
 *     shapeLeaderboardSnapshot / shapeNotificationEvent / dispatchGameEvent 不依赖 wx，可单测
 *
 * 本文件为 ws.js 的类型化版本（R13 P0② T2）：接口契约收口于本文件，
 * 行为与原实现完全一致；所有具名导出与默认导出（DashboardSocket）保持不变。
 *
 * 后端契约（backend/internal/service/dashboard_service.go）：
 *   GET /ws/dashboard 广播 DashboardSnapshot，字段：
 *     type, ts(ms), total_recycled_kg, total_carbon_kg, active_points,
 *     today_orders, total_users, points_circulated, recovery_points[]
 */

export const RING_BUFFER_MAX = 60
export const HEARTBEAT_INTERVAL = 20000
export const BACKOFF_BASE_DELAY = 1000
export const BACKOFF_CAP = 30000
const HEARTBEAT_PAYLOAD = JSON.stringify({ type: 'ping' })

/** 后端实时看板快照（GET /ws/dashboard 广播） */
export interface DashboardSnapshot {
  type?: string
  ts?: number
  total_recycled_kg?: number
  total_carbon_kg?: number
  active_points?: number
  today_orders?: number
  total_users?: number
  points_circulated?: number
  recovery_points?: unknown[]
}

/** 归一化后的图表序列点 */
export interface SnapshotPoint {
  ts: number
  recycled: number
  carbon: number
}

/** 实时消息（任意对象） */
export interface RealtimeMessage {
  [key: string]: unknown
}

/** 归一化排行榜实时快照 */
export interface LeaderboardSnapshot {
  type: string
  ts: number
  scope: string
  metric: string
  frozen: boolean
  freezeLabel: string
  freezeCountdownSec: number
  totalCarbonKg: number
  participants: number
  teams: unknown[]
  personal: unknown[]
}

/** 归一化通知实时事件 */
export interface NotificationEvent {
  type: string
  ts: number
  data: Record<string, unknown> | null
}

/** game_event 载荷（OP-3 动画驱动） */
export interface GameEvent {
  sub: string
  data: Record<string, unknown>
}

export type MessageCallback = (data: unknown) => void
export type ErrorCallback = (err: unknown) => void
export type OpenCallback = () => void
export type CloseCallback = () => void

export interface DashboardSocketOptions {
  url?: string
  wx?: any
  maxReconnectDelay?: number
  baseDelay?: number
  heartbeatInterval?: number
  max?: number
}

export interface RealtimeSocketOptions {
  url?: string
  WebSocket?: typeof WebSocket
  maxReconnectDelay?: number
  baseDelay?: number
  heartbeatInterval?: number
  heartbeatPayload?: string
  shape?: (raw: any) => any
}

/**
 * 将后端 DashboardSnapshot 归一化为图表序列点（纯函数）。
 */
export function shapeSnapshot(raw: unknown): SnapshotPoint {
  if (!raw || typeof raw !== 'object') {
    return { ts: 0, recycled: 0, carbon: 0 }
  }
  const r = raw as Record<string, unknown>
  return {
    ts: Number(r.ts) || 0,
    recycled: Number(r.total_recycled_kg) || 0,
    carbon: Number(r.total_carbon_kg) || 0,
  }
}

/**
 * 向环形缓冲追加一个点；超出 max 时丢弃最旧（内存水位降级，防 OOM）。
 * 返回新数组（不可变更新，便于 Vue 响应式替换）。
 */
export function appendToRingBuffer(
  buffer: SnapshotPoint[],
  point: SnapshotPoint,
  max: number = RING_BUFFER_MAX
): SnapshotPoint[] {
  const next = Array.isArray(buffer) ? buffer.slice() : []
  next.push(point)
  while (next.length > max) next.shift()
  return next
}

/**
 * 从初始缓冲 + 一批快照构建环形缓冲（冷启动 / 回放 / 缓存恢复）。
 */
export function buildRingBuffer(
  initial: SnapshotPoint[] = [],
  snapshots: unknown[] = [],
  max: number = RING_BUFFER_MAX
): SnapshotPoint[] {
  let buf = Array.isArray(initial) ? initial.slice() : []
  for (const s of snapshots) {
    buf = appendToRingBuffer(buf, shapeSnapshot(s), max)
  }
  return buf
}

/**
 * DashboardSocket - 小程序 WebSocket 客户端（封装重连 + 心跳）。
 * 用法：
 *   const s = new DashboardSocket({ url })
 *   s.onMessage(onSnap).onError(onErr).onOpen(onOpen).onClose(onClose)
 *   s.connect()
 */
export class DashboardSocket {
  url: string
  wx: any
  maxReconnectDelay: number
  baseDelay: number
  heartbeatInterval: number
  max: number

  private _messageCb: MessageCallback | null
  private _errorCb: ErrorCallback | null
  private _openCb: OpenCallback | null
  private _closeCb: CloseCallback | null

  private _reconnectAttempts: number
  private _closedByUser: boolean
  private _task: any
  private _heartbeatTimer: ReturnType<typeof setInterval> | null
  private _reconnectTimer: ReturnType<typeof setTimeout> | null

  constructor(options: DashboardSocketOptions = {}) {
    this.url = options.url || ''
    // 优先使用注入的 wx（便于测试），否则回退全局 wx
    this.wx = options.wx || (typeof wx !== 'undefined' ? wx : undefined)
    this.maxReconnectDelay = options.maxReconnectDelay || BACKOFF_CAP
    this.baseDelay = options.baseDelay || BACKOFF_BASE_DELAY
    this.heartbeatInterval = options.heartbeatInterval || HEARTBEAT_INTERVAL
    this.max = options.max || RING_BUFFER_MAX

    this._messageCb = null
    this._errorCb = null
    this._openCb = null
    this._closeCb = null

    this._reconnectAttempts = 0
    this._closedByUser = false
    this._task = null
    this._heartbeatTimer = null
    this._reconnectTimer = null
  }

  /** 注册消息回调（支持链式） */
  onMessage(cb: MessageCallback): this {
    this._messageCb = cb
    return this
  }
  onError(cb: ErrorCallback): this {
    this._errorCb = cb
    return this
  }
  onOpen(cb: OpenCallback): this {
    this._openCb = cb
    return this
  }
  onClose(cb: CloseCallback): this {
    this._closeCb = cb
    return this
  }

  /** 建立连接（首次或重连入口） */
  connect(): this {
    if (!this.wx) throw new Error('wx runtime not available')
    this._closedByUser = false
    this._openSocket()
    return this
  }

  private _openSocket(): void {
    let task: any = null
    try {
      task = this.wx.connectSocket({ url: this.url })
    } catch (e) {
      // connectSocket 同步抛错（极端），视为错误并触发重连
      this._handleError(e)
      return
    }
    this._task = task

    const onOpen = () => this._handleOpen()
    const onMessage = (res: any) => this._handleMessage(res)
    const onClose = () => this._handleClose()
    const onError = (err: any) => this._handleError(err)

    if (task && typeof task.onOpen === 'function') {
      // 新版基础库：SocketTask 实例回调
      task.onOpen(onOpen)
      task.onMessage(onMessage)
      task.onClose(onClose)
      task.onError(onError)
    } else if (this.wx.onSocketOpen) {
      // 旧版基础库：全局回调
      this.wx.onSocketOpen(onOpen)
      this.wx.onSocketMessage(onMessage)
      this.wx.onSocketClose(onClose)
      this.wx.onSocketError(onError)
    }
  }

  private _handleOpen(): void {
    this._reconnectAttempts = 0
    this._startHeartbeat()
    if (this._openCb) this._openCb()
  }

  private _handleMessage(res: any): void {
    if (!this._messageCb) return
    let payload = res && res.data != null ? res.data : res
    let parsed: any = payload
    if (typeof payload === 'string') {
      try {
        parsed = JSON.parse(payload)
      } catch (e) {
        parsed = null
      }
    }
    if (parsed) this._messageCb(parsed)
  }

  private _handleClose(): void {
    this._stopHeartbeat()
    if (this._closedByUser) return
    this._scheduleReconnect()
    if (this._closeCb) this._closeCb()
  }

  private _handleError(err: unknown): void {
    this._stopHeartbeat()
    if (this._errorCb) this._errorCb(err)
    if (this._closedByUser) return
    this._scheduleReconnect()
  }

  /** 指数退避重连：base * 2^attempts，封顶 maxReconnectDelay */
  private _scheduleReconnect(): void {
    if (this._reconnectTimer != null) return // 已在退避中，避免定时器叠加
    const delay = Math.min(
      this.baseDelay * Math.pow(2, this._reconnectAttempts),
      this.maxReconnectDelay
    )
    this._reconnectAttempts += 1
    this._reconnectTimer = setTimeout(() => {
      this._reconnectTimer = null
      this.connect()
    }, delay)
  }

  private _startHeartbeat(): void {
    if (this._heartbeatTimer != null) return
    this._heartbeatTimer = setInterval(() => this._sendPing(), this.heartbeatInterval)
  }

  private _stopHeartbeat(): void {
    if (this._heartbeatTimer != null) {
      clearInterval(this._heartbeatTimer)
      this._heartbeatTimer = null
    }
  }

  /** 心跳：发送 ping，服务端若不期望则静默忽略（安全 no-op） */
  private _sendPing(): void {
    if (!this.wx || typeof this.wx.sendSocketMessage !== 'function') return
    try {
      this.wx.sendSocketMessage({ data: HEARTBEAT_PAYLOAD })
    } catch (e) {
      // 忽略：不影响主数据流
    }
  }

  /** 主动关闭（不再重连） */
  close(): void {
    this._closedByUser = true
    this._stopHeartbeat()
    if (this._reconnectTimer != null) {
      clearTimeout(this._reconnectTimer)
      this._reconnectTimer = null
    }
    if (this.wx && typeof this.wx.closeSocket === 'function') {
      try {
        this.wx.closeSocket()
      } catch (e) {
        /* noop */
      }
    }
    if (this._task && typeof this._task.close === 'function') {
      try {
        this._task.close()
      } catch (e) {
        /* noop */
      }
    }
  }
}

// ==================== 通用实时 JSON 通道（浏览器原生 WebSocket） ====================
// 用于后端新增的 /ws/leaderboard（SP-1 实时大屏 / 排行榜）与 /ws/notify（FE-3 通知实时推送）。
// 与 DashboardSocket 分工：DashboardSocket 面向 wx.connectSocket（看板历史实现），
// RealtimeSocket 面向浏览器原生 WebSocket（C 端 H5 / 管理端 Web），二者重连 / 心跳逻辑一致。

/** 用户实时通知房间（与后端 ws.Hub 的 user:{id} 房间对齐） */
export const NOTIFY_ROOM_USER = (uid: string | number): string => `user:${uid}`
/** 排行榜实时广播房间 */
export const NOTIFY_ROOM_BOARD = 'board:live'

/**
 * 解析后端实时消息（容错：字符串→JSON，失败返回 null 不抛）。
 */
export function parseRealtimeMessage(raw: unknown): RealtimeMessage | null {
  if (raw == null) return null
  if (typeof raw === 'object') return raw as RealtimeMessage
  if (typeof raw === 'string') {
    try {
      return JSON.parse(raw) as RealtimeMessage
    } catch (e) {
      return null
    }
  }
  return null
}

/**
 * 归一化排行榜实时快照为图表序列点（纯函数，对接 backend BigScreenService.LeaderboardSnapshot）。
 */
export function shapeLeaderboardSnapshot(raw: unknown): LeaderboardSnapshot {
  if (!raw || typeof raw !== 'object') {
    return {
      type: 'leaderboard_snapshot',
      ts: 0,
      scope: 'all',
      metric: 'carbon',
      frozen: false,
      freezeLabel: '',
      freezeCountdownSec: 0,
      totalCarbonKg: 0,
      participants: 0,
      teams: [],
      personal: [],
    }
  }
  const r = raw as Record<string, unknown>
  return {
    type: (r.type as string) || 'leaderboard_snapshot',
    ts: Number(r.ts) || 0,
    scope: (r.scope as string) || 'all',
    metric: (r.metric as string) || 'carbon',
    frozen: Boolean(r.frozen),
    freezeLabel: (r.freeze_label as string) || (r.freezeLabel as string) || '',
    freezeCountdownSec:
      Number(r.freeze_countdown_sec != null ? r.freeze_countdown_sec : r.freezeCountdownSec) || 0,
    totalCarbonKg: Number(r.total_carbon_kg) || 0,
    participants: Number(r.participants) || 0,
    teams: Array.isArray(r.teams) ? (r.teams as unknown[]) : [],
    personal: Array.isArray(r.personal) ? (r.personal as unknown[]) : [],
  }
}

/**
 * 归一化通知实时事件（纯函数，对接 backend NotificationService.NotificationEnvelope）。
 */
export function shapeNotificationEvent(raw: unknown): NotificationEvent {
  if (!raw || typeof raw !== 'object') {
    return { type: 'notification', ts: 0, data: null }
  }
  const r = raw as Record<string, unknown>
  return {
    type: (r.type as string) || 'notification',
    ts: Number(r.ts) || 0,
    data: (r.data as Record<string, unknown>) || null,
  }
}

/**
 * RealtimeSocket - 基于浏览器原生 WebSocket 的实时 JSON 通道（封装重连 + 心跳）。
 * 支持注入 WebSocket 实现（options.WebSocket）以便单测；支持消息归一化（options.shape）。
 */
export class RealtimeSocket {
  url: string
  WebSocketImpl: typeof WebSocket | undefined
  maxReconnectDelay: number
  baseDelay: number
  heartbeatInterval: number
  heartbeatPayload: string

  private _shape: (raw: any) => any
  private _messageCb: MessageCallback | null
  private _openCb: OpenCallback | null
  private _closeCb: CloseCallback | null
  private _errorCb: ErrorCallback | null

  private _reconnectAttempts: number
  private _closedByUser: boolean
  private _ws: WebSocket | null
  private _heartbeatTimer: ReturnType<typeof setInterval> | null
  private _reconnectTimer: ReturnType<typeof setTimeout> | null

  constructor(options: RealtimeSocketOptions = {}) {
    this.url = options.url || ''
    this.WebSocketImpl =
      options.WebSocket || (typeof WebSocket !== 'undefined' ? WebSocket : undefined)
    this.maxReconnectDelay = options.maxReconnectDelay || BACKOFF_CAP
    this.baseDelay = options.baseDelay || BACKOFF_BASE_DELAY
    this.heartbeatInterval = options.heartbeatInterval || HEARTBEAT_INTERVAL
    this.heartbeatPayload = options.heartbeatPayload || JSON.stringify({ type: 'ping' })
    // 消息归一化函数（默认透传）
    this._shape = typeof options.shape === 'function' ? options.shape : (x: any) => x

    this._messageCb = null
    this._openCb = null
    this._closeCb = null
    this._errorCb = null

    this._reconnectAttempts = 0
    this._closedByUser = false
    this._ws = null
    this._heartbeatTimer = null
    this._reconnectTimer = null
  }

  /** 注册消息回调（支持链式） */
  onMessage(cb: MessageCallback): this {
    this._messageCb = cb
    return this
  }
  onOpen(cb: OpenCallback): this {
    this._openCb = cb
    return this
  }
  onClose(cb: CloseCallback): this {
    this._closeCb = cb
    return this
  }
  onError(cb: ErrorCallback): this {
    this._errorCb = cb
    return this
  }

  /** 建立连接（首次或重连入口） */
  connect(): this {
    if (!this.WebSocketImpl) throw new Error('WebSocket runtime not available')
    this._closedByUser = false
    this._openSocket()
    return this
  }

  private _openSocket(): void {
    const Impl = this.WebSocketImpl
    if (!Impl) {
      this._handleError(new Error('WebSocket runtime not available'))
      return
    }
    let ws: WebSocket
    try {
      ws = new Impl(this.url)
    } catch (e) {
      this._handleError(e)
      return
    }
    this._ws = ws
    ws.onopen = () => this._handleOpen()
    ws.onmessage = (ev: MessageEvent) => this._handleMessage(ev)
    ws.onclose = () => this._handleClose()
    ws.onerror = (err: any) => this._handleError(err)
  }

  private _handleOpen(): void {
    this._reconnectAttempts = 0
    this._startHeartbeat()
    if (this._openCb) this._openCb()
  }

  private _handleMessage(ev: MessageEvent): void {
    if (!this._messageCb) return
    const parsed = parseRealtimeMessage(ev && ev.data != null ? ev.data : ev)
    if (parsed) this._messageCb(this._shape(parsed))
  }

  private _handleClose(): void {
    this._stopHeartbeat()
    if (this._closedByUser) return
    this._scheduleReconnect()
    if (this._closeCb) this._closeCb()
  }

  private _handleError(err: unknown): void {
    this._stopHeartbeat()
    if (this._errorCb) this._errorCb(err)
    if (this._closedByUser) return
    this._scheduleReconnect()
  }

  /** 指数退避重连：base * 2^attempts，封顶 maxReconnectDelay */
  private _scheduleReconnect(): void {
    if (this._reconnectTimer != null) return // 已在退避中，避免定时器叠加
    const delay = Math.min(
      this.baseDelay * Math.pow(2, this._reconnectAttempts),
      this.maxReconnectDelay
    )
    this._reconnectAttempts += 1
    this._reconnectTimer = setTimeout(() => {
      this._reconnectTimer = null
      this.connect()
    }, delay)
  }

  private _startHeartbeat(): void {
    if (this._heartbeatTimer != null) return
    this._heartbeatTimer = setInterval(() => this._sendPing(), this.heartbeatInterval)
  }

  private _stopHeartbeat(): void {
    if (this._heartbeatTimer != null) {
      clearInterval(this._heartbeatTimer)
      this._heartbeatTimer = null
    }
  }

  /** 心跳：发送 ping（服务端若不期望则静默忽略） */
  private _sendPing(): void {
    if (!this._ws || typeof this._ws.send !== 'function') return
    try {
      this._ws.send(this.heartbeatPayload)
    } catch (e) {
      /* noop */
    }
  }

  /** 主动发送（业务指令，如订阅房间） */
  send(data: unknown): boolean {
    if (!this._ws || typeof this._ws.send !== 'function') return false
    try {
      this._ws.send(typeof data === 'string' ? data : JSON.stringify(data))
      return true
    } catch (e) {
      return false
    }
  }

  /** 主动关闭（不再重连） */
  close(): void {
    this._closedByUser = true
    this._stopHeartbeat()
    if (this._reconnectTimer != null) {
      clearTimeout(this._reconnectTimer)
      this._reconnectTimer = null
    }
    if (this._ws && typeof this._ws.close === 'function') {
      try {
        this._ws.close()
      } catch (e) {
        /* noop */
      }
    }
    this._ws = null
  }
}

/** 排行榜实时通道（/ws/leaderboard，默认按 carbon/all 维度，对接 SP-1） */
export class LeaderboardSocket extends RealtimeSocket {
  constructor(options: RealtimeSocketOptions = {}) {
    super({ ...options, shape: shapeLeaderboardSnapshot })
  }
}

/** 通知实时通道（/ws/notify，对接 FE-3 用户通知房间 user:{id}） */
export class NotifySocket extends RealtimeSocket {
  constructor(options: RealtimeSocketOptions = {}) {
    super({ ...options, shape: shapeNotificationEvent })
  }
}

// ==================== game_event 分发（OP-3 动画驱动） ====================
// 后端在回收核验落库后通过 user:{id} 房间推送 type=game_event 消息
// （见 docs/R12-second-wave-ARCHITECTURE.md §0 Q3）。这里统一从 notify 通道
// 解耦地剥离 game_event 并转发给 gamification store 的动画队列。

let gameEventHandler: ((evt: GameEvent) => void) | null = null

/**
 * 注册 game_event 处理器（由 gamification store 注入，避免循环依赖）。
 */
export function setGameEventHandler(handler: (evt: GameEvent) => void): void {
  gameEventHandler = handler
}

/**
 * 归一化并分发一条实时消息：识别 type=game_event 的载荷，提取 { sub, data }。
 * 非 game_event 的消息原样回传，供上层（notify/leaderboard）继续处理。
 * @returns game_event 返回 null（已消费），其余返回原消息
 */
export function dispatchGameEvent(raw: unknown): unknown {
  if (!raw || typeof raw !== 'object') return raw
  const r = raw as Record<string, unknown>
  if (r.type === 'game_event' && r.sub) {
    if (typeof gameEventHandler === 'function') {
      gameEventHandler({ sub: r.sub as string, data: (r.data as Record<string, unknown>) || {} })
    }
    return null
  }
  return raw
}

export default DashboardSocket
