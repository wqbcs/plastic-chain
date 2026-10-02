/**
 * rum.ts - 真实用户监控（RUM）埋点（零依赖实现，对齐 OP-1 ⑤）
 *
 * 设计依据：docs/R12-first-wave-PRD.md P0-1 (OP-1) 验收 ⑤
 *   - 前端异常 / 核心性能指标（LCP/CLS/INP/FCP）全量上报，守护首屏 ≤2s。
 *   - 不引入 web-vitals / aegis-mp-sdk 等第三方 SDK，避免新增依赖与公网数据合规风险；
 *     核心指标通过浏览器原生 PerformanceObserver 采集，上报走 navigator.sendBeacon
 *     （小程序回退 wx.request），失败静默、绝不阻断主流程。
 *   - 所有采集点纯函数化（reportMetric / measureApi / reportError），便于单测。
 *
 * 本文件为 rum.js 的类型化版本（R13 P0② T2）：接口契约收口于本文件，
 * 行为与原实现完全一致；导出的默认对象与具名导出签名保持不变。
 */

/** 核心 Web 指标快照 */
export interface CoreVitals {
  lcp: number | null
  cls: number | null
  inp: number | null
  fcp: number | null
}

/** 单条缓冲指标 */
export interface MetricEntry {
  name: string
  value: number | string
  ts: number
  [key: string]: unknown
}

/** RUM 模块内部状态 */
export interface RumState {
  endpoint: string
  appId: string
  enabled: boolean
  sampleRate: number
  buffer: MetricEntry[]
  maxBatch: number
  metrics: CoreVitals
  observers: PerformanceObserver[]
}

/** configureRUM / initRUM 的配置项 */
export interface ConfigureOptions {
  endpoint?: string
  appId?: string
  sampleRate?: number
  enabled?: boolean
}

/** measureApi 的结果维度 */
export interface MeasureApiResult {
  ok?: boolean
  status?: number
}

/** transport 上报的批量载荷 */
export interface RumBatchPayload {
  appId: string
  sentAt: string
  metrics: MetricEntry[]
}

/** PerformanceEntry 子类型在采集时可能携带的扩展字段（结构兼容，按需取值） */
interface VitalEntry extends PerformanceEntry {
  renderTime?: number
  loadTime?: number
  value?: number
  hadRecentInput?: boolean
  processingEnd?: number
}

// —— 端点 / 采样率来源于构建期环境变量（可选）——
function resolveEndpoint(): string {
  try {
    return (import.meta && import.meta.env && import.meta.env.VITE_RUM_ENDPOINT) || ''
  } catch (e) {
    return ''
  }
}

const state: RumState = {
  endpoint: resolveEndpoint(),
  appId: '',
  enabled: true,
  sampleRate: 1, // 1 = 全量；0 = 关闭
  buffer: [], // 待上报指标队列
  maxBatch: 10, // 达到该批量即触发 flush
  metrics: { lcp: null, cls: null, inp: null, fcp: null },
  observers: [], // 已注册的 PerformanceObserver，用于销毁
}

/** 当前时间戳（ms，采用墙钟时钟以与 measureApi 的 startTs 同基准） */
function now(): number {
  return Date.now()
}

/** 按采样率决定是否采集（避免高频噪声影响上报量） */
function sampled(): boolean {
  if (!state.enabled) return false
  if (state.sampleRate >= 1) return true
  if (state.sampleRate <= 0) return false
  return Math.random() < state.sampleRate
}

/**
 * 配置 RUM（可在 initRUM 之前单独调用覆盖默认值）
 */
export function configureRUM(options: ConfigureOptions = {}): void {
  if (typeof options.endpoint === 'string') state.endpoint = options.endpoint
  if (typeof options.appId === 'string') state.appId = options.appId
  if (typeof options.sampleRate === 'number') state.sampleRate = options.sampleRate
  if (typeof options.enabled === 'boolean') state.enabled = options.enabled
}

/** 批量上报传输层：优先 sendBeacon，回退 fetch(keepalive)，再回退 wx.request */
function transport(payload: RumBatchPayload): boolean {
  let body: string
  try {
    body = JSON.stringify(payload)
  } catch (e) {
    return false
  }
  try {
    if (typeof navigator !== 'undefined' && typeof navigator.sendBeacon === 'function') {
      const blob = new Blob([body], { type: 'application/json' })
      return navigator.sendBeacon(state.endpoint, blob)
    }
  } catch (e) {
    /* noop -> 继续回退 */
  }
  try {
    if (typeof fetch !== 'undefined') {
      fetch(state.endpoint, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body,
        keepalive: true,
      }).catch(() => {})
      return true
    }
  } catch (e) {
    /* noop */
  }
  try {
    if (typeof wx !== 'undefined' && wx && typeof wx.request === 'function') {
      wx.request({ url: state.endpoint, method: 'POST', data: payload })
      return true
    }
  } catch (e) {
    /* noop */
  }
  return false
}

/** 将缓冲队列发送到端点（无端点则只清空，避免无限堆积） */
function flush(): void {
  if (state.buffer.length === 0) return
  const batch = state.buffer.slice()
  state.buffer = []
  if (!state.endpoint) return
  transport({
    appId: state.appId,
    sentAt: new Date().toISOString(),
    metrics: batch,
  })
}

/**
 * 上报单条指标（统一入口）
 * @param name 指标名（如 lcp / cls / api / error）
 * @param value 指标值
 * @param opts 附加维度（apiName / ok / status / message ...）
 */
export function reportMetric(name: string, value: number | string, opts: Record<string, unknown> = {}): void {
  if (!sampled()) return
  state.buffer.push({
    name,
    value,
    ts: Date.now(),
    ...opts,
  })
  if (state.buffer.length >= state.maxBatch) flush()
}

/**
 * 测量一次接口 / 任务耗时
 * @param name 接口或任务名
 * @param startTs 开始时间戳（建议 performance.now() 或 Date.now()）
 * @param result 结果维度（ok / status）
 * @returns 耗时（ms）
 */
export function measureApi(name: string, startTs: number, result: MeasureApiResult = {}): number {
  const duration = Math.max(0, now() - (startTs || 0))
  reportMetric('api', duration, {
    apiName: name,
    ok: result.ok !== false,
    status: typeof result.status === 'number' ? result.status : undefined,
  })
  return duration
}

/**
 * 上报异常（OP-1 ⑤ 全量异常上报）
 * @param err 错误对象或任意值
 * @param info 附加信息（page / phase ...）
 */
export function reportError(err: unknown, info: Record<string, unknown> = {}): void {
  reportMetric('error', 1, {
    message: err && (err as { message?: string }).message ? (err as { message?: string }).message : String(err),
    info: typeof info === 'object' && info !== null ? info : { info },
  })
}

// —— 以下为核心 Web 指标采集（仅浏览器环境、且支持 PerformanceObserver 时启用）——

function observe(name: string, entryHandler: (entry: PerformanceEntry) => void): void {
  if (typeof PerformanceObserver === 'undefined') return
  try {
    const obs = new PerformanceObserver((list) => {
      const entries = list.getEntries()
      for (const entry of entries) entryHandler(entry)
    })
    obs.observe({ type: name, buffered: true })
    state.observers.push(obs)
  } catch (e) {
    // 某些指标在该浏览器不支持，忽略
  }
}

function collectCoreVitals(): void {
  // LCP：页面最大内容绘制
  observe('largest-contentful-paint', (entry) => {
    const e = entry as VitalEntry
    state.metrics.lcp = e.renderTime ?? e.loadTime ?? 0
    reportMetric('lcp', state.metrics.lcp)
  })
  // CLS：累计布局偏移（取最新值）
  observe('layout-shift', (entry) => {
    const e = entry as VitalEntry
    if (!e.hadRecentInput) {
      state.metrics.cls = (state.metrics.cls || 0) + (e.value ?? 0)
      reportMetric('cls', state.metrics.cls)
    }
  })
  // FCP：首次内容绘制
  observe('paint', (entry) => {
    if (entry.name === 'first-contentful-paint') {
      state.metrics.fcp = entry.startTime || 0
      reportMetric('fcp', state.metrics.fcp)
    }
  })
  // INP：交互到下一次绘制（取最大耗时）
  observe('event', (entry) => {
    const e = entry as VitalEntry
    const v = (e.processingEnd ?? 0) - entry.startTime
    if (v > (state.metrics.inp || 0)) {
      state.metrics.inp = v
      reportMetric('inp', v)
    }
  })
}

/**
 * 初始化 RUM：绑定核心指标采集 + 页面卸载前 flush。
 * 不抛异常；无 PerformanceObserver 时仅启用手动埋点。
 * @returns 当前 RUM 内部状态（便于调试）
 */
export function initRUM(options: ConfigureOptions = {}): RumState {
  configureRUM(options)
  try {
    collectCoreVitals()
  } catch (e) {
    /* noop */
  }
  try {
    const onHide = () => flush()
    if (typeof window !== 'undefined' && typeof window.addEventListener === 'function') {
      window.addEventListener('pagehide', onHide)
      window.addEventListener('visibilitychange', () => {
        if (typeof document !== 'undefined' && document.visibilityState === 'hidden') flush()
      })
    }
  } catch (e) {
    /* noop */
  }
  return state
}

/** 读取当前已采集的核心指标快照（供调试 / 测试） */
export function getCoreVitals(): CoreVitals {
  return { ...state.metrics }
}

/** 读取缓冲队列长度与已配置端点（供调试 / 测试） */
export function getBufferedMetrics(): { endpoint: string; bufferLength: number; metrics: CoreVitals } {
  return {
    endpoint: state.endpoint,
    bufferLength: state.buffer.length,
    metrics: { ...state.metrics },
  }
}

// —— 仅测试使用：重置模块内部状态 ——
export function _resetRUM(): void {
  state.endpoint = resolveEndpoint()
  state.appId = ''
  state.enabled = true
  state.sampleRate = 1
  state.buffer = []
  state.metrics = { lcp: null, cls: null, inp: null, fcp: null }
  state.observers.forEach((o) => {
    try {
      o.disconnect()
    } catch (e) {
      /* noop */
    }
  })
  state.observers = []
}

export default {
  configureRUM,
  initRUM,
  reportMetric,
  measureApi,
  reportError,
  getCoreVitals,
  getBufferedMetrics,
  _resetRUM,
}
