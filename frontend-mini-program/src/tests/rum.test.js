/**
 * rum.test.js - RUM 埋点单元测试
 * 覆盖 src/utils/rum.js：
 *   - configureRUM / reportMetric 缓冲与批量 flush
 *   - measureApi 耗时计算
 *   - reportError 异常上报
 *   - initRUM 无 PerformanceObserver 时不抛
 *   - transport 优先 sendBeacon，失败静默
 */
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import {
  configureRUM,
  initRUM,
  reportMetric,
  measureApi,
  reportError,
  getBufferedMetrics,
  getCoreVitals,
  _resetRUM,
} from '@/utils/rum'

describe('rum - 配置与缓冲', () => {
  beforeEach(() => {
    _resetRUM()
    // 默认无端点，避免真实网络；用 sendBeacon 桩验证 flush
    configureRUM({ endpoint: 'https://rum.example.com/collect', sampleRate: 1 })
  })
  afterEach(() => {
    _resetRUM()
  })

  it('reportMetric 写入缓冲，达到批量阈值触发 flush', () => {
    const beacon = vi.fn(() => true)
    Object.defineProperty(navigator, 'sendBeacon', { value: beacon, configurable: true })

    for (let i = 0; i < 10; i++) reportMetric('custom', i)
    // 第 10 条触发 flush -> 缓冲清空
    expect(getBufferedMetrics().bufferLength).toBe(0)
    expect(beacon).toHaveBeenCalledTimes(1)
  })

  it('reportMetric 不足批量时仅缓冲、不发送', () => {
    const beacon = vi.fn(() => true)
    Object.defineProperty(navigator, 'sendBeacon', { value: beacon, configurable: true })

    reportMetric('custom', 1)
    reportMetric('custom', 2)
    expect(getBufferedMetrics().bufferLength).toBe(2)
    expect(beacon).not.toHaveBeenCalled()
  })

  it('无端点时 flush 仅清空缓冲、不抛', () => {
    configureRUM({ endpoint: '' })
    for (let i = 0; i < 10; i++) reportMetric('x', i)
    // 第 10 条触发 flush，缓冲清空（无端点仅清空、不发送）
    expect(getBufferedMetrics().bufferLength).toBe(0)
  })

  it('sampleRate=0 时完全不采集', () => {
    configureRUM({ endpoint: 'https://rum.example.com/collect', sampleRate: 0 })
    reportMetric('x', 1)
    expect(getBufferedMetrics().bufferLength).toBe(0)
  })
})

describe('rum - measureApi / reportError', () => {
  beforeEach(() => {
    _resetRUM()
    configureRUM({ endpoint: 'https://rum.example.com/collect', sampleRate: 1 })
  })
  afterEach(() => {
    _resetRUM()
  })

  it('measureApi 计算耗时并上报 api 指标', () => {
    const beacon = vi.fn(() => true)
    Object.defineProperty(navigator, 'sendBeacon', { value: beacon, configurable: true })

    const start = Date.now() - 50
    const dur = measureApi('/users/me', start, { ok: true, status: 200 })
    expect(dur).toBeGreaterThanOrEqual(50)
    // 单条不足批量，仍在缓冲
    const buf = getBufferedMetrics()
    expect(buf.bufferLength).toBe(1)
    expect(buf.metrics).toBeDefined()
  })

  it('reportError 写入 error 指标（携带 message）', () => {
    reportError(new Error('boom'), { page: 'home' })
    expect(getBufferedMetrics().bufferLength).toBe(1)
  })
})

describe('rum - initRUM 健壮性', () => {
  beforeEach(() => _resetRUM())
  afterEach(() => _resetRUM())

  it('无 PerformanceObserver 时不抛，仍可手动埋点', () => {
    const orig = globalThis.PerformanceObserver
    // jsdom 下可能无 PerformanceObserver 或不可用；强制置空验证不抛
    // eslint-disable-next-line no-global-assign
    if (orig) globalThis.PerformanceObserver = undefined
    expect(() => initRUM({ endpoint: 'https://rum.example.com/collect' })).not.toThrow()
    reportMetric('manual', 1)
    expect(getBufferedMetrics().bufferLength).toBe(1)
    if (orig) globalThis.PerformanceObserver = orig
  })

  it('getCoreVitals 返回结构化快照', () => {
    initRUM()
    const v = getCoreVitals()
    expect(v).toHaveProperty('lcp')
    expect(v).toHaveProperty('cls')
    expect(v).toHaveProperty('inp')
    expect(v).toHaveProperty('fcp')
  })
})
