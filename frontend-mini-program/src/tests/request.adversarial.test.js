/**
 * request.adversarial.test.js - OP-2 对抗性单测（工程师易漏边界）
 *   - 服务端 500（reject + response.status=500）必须触发重试而非立即抛
 *   - 重试退避计时（retryDelay * (attempt+1)）指数增长
 *   - 「离线→恢复→成功」序列：离线首调立即抛 offline 且零请求；恢复后成功
 *   - getOfflineState / 离线错误对象形态
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'

vi.mock('@/api', () => ({
  __esModule: true,
  default: { request: vi.fn() },
}))

import api from '@/api'
import { requestWithRetry, getOfflineState } from '@/utils/request'

function setOnline(v) {
  Object.defineProperty(navigator, 'onLine', { value: v, configurable: true })
}

beforeEach(() => {
  vi.clearAllMocks()
  setOnline(true)
})
afterEach(() => {
  vi.restoreAllMocks()
})

describe('requestWithRetry 对抗 - 服务端 500 触发重试', () => {
  it('✓ 服务端 500（reject + response.status=500）按上限重试后抛出并触发 onError', async () => {
    const serverErr = Object.assign(new Error('server 500'), {
      response: { status: 500, data: { code: 5001 } },
    })
    api.request.mockRejectedValue(serverErr)
    const onError = vi.fn()
    await expect(
      requestWithRetry({ url: '/x' }, { retries: 2, retryDelay: 1, onError })
    ).rejects.toMatchObject({ response: { status: 500 } })
    // 首次 + 2 次重试 = 3 次请求。
    expect(api.request).toHaveBeenCalledTimes(3)
    expect(onError).toHaveBeenCalled()
  })

  it('✓ 业务错误（HTTP 200 + code!=0）不重试，原样返回信封', async () => {
    api.request.mockResolvedValue({ code: 4001, message: 'bad', data: null })
    const res = await requestWithRetry({ url: '/x' }, { retries: 2, retryDelay: 1 })
    expect(res.code).toBe(4001)
    expect(api.request).toHaveBeenCalledTimes(1)
  })
})

describe('requestWithRetry 对抗 - 4xx 不该重试', () => {
  it('✓ 404 查无此条：只请求一次，不空转退避', async () => {
    api.request.mockRejectedValue(Object.assign(new Error('request failed'), { response: { status: 404 } }))
    await expect(requestWithRetry({ url: '/x' }, { retries: 2, retryDelay: 10 })).rejects.toMatchObject({
      response: { status: 404 },
    })
    // 结论是确定的，重试只会把「立刻」拖成三秒。
    expect(api.request).toHaveBeenCalledTimes(1)
  })

  it('✓ 401 刷新后仍失效 / 422 参数不对：也不重试', async () => {
    for (const status of [401, 422, 400]) {
      vi.clearAllMocks()
      api.request.mockRejectedValue(Object.assign(new Error('x'), { response: { status } }))
      await expect(requestWithRetry({ url: '/x' }, { retries: 2, retryDelay: 1 })).rejects.toBeTruthy()
      expect(api.request).toHaveBeenCalledTimes(1)
    }
  })

  it('✓ 5xx / 408 / 429 仍然重试（这些过一会儿真的可能好）', async () => {
    for (const status of [500, 503, 408, 429]) {
      vi.clearAllMocks()
      api.request.mockRejectedValue(Object.assign(new Error('x'), { response: { status } }))
      await expect(requestWithRetry({ url: '/x' }, { retries: 2, retryDelay: 1 })).rejects.toBeTruthy()
      expect(api.request).toHaveBeenCalledTimes(3)
    }
  })
})

describe('requestWithRetry 对抗 - 退避计时', () => {
  it('✓ 重试延迟随次数指数退避 retryDelay*(attempt+1)', async () => {
    // Spy on setTimeout (real timers) to capture the backoff delays actually used.
    const delays = []
    const realSetTimeout = global.setTimeout
    vi.spyOn(global, 'setTimeout').mockImplementation((fn, ms) => {
      delays.push(ms)
      return realSetTimeout(fn, ms)
    })

    api.request.mockRejectedValue(new Error('net'))
    await expect(
      requestWithRetry({ url: '/x' }, { retries: 2, retryDelay: 10 })
    ).rejects.toThrow()

    expect(api.request).toHaveBeenCalledTimes(3) // 首次 + 2 次重试
    // 两次重试的延迟：attempt0 -> 10，attempt1 -> 20（指数退避）。
    expect(delays).toEqual([10, 20])
  })
})

describe('requestWithRetry 对抗 - 离线→恢复→成功 序列', () => {
  it('✓ 离线首次直接抛 offline（零请求）；恢复在线后重试成功', async () => {
    setOnline(false)
    const e = await requestWithRetry({ url: '/x' }, {}).catch((err) => err)
    expect(e.offline).toBe(true)
    expect(api.request).not.toHaveBeenCalled()

    setOnline(true)
    api.request.mockResolvedValueOnce({ code: 0, message: 'ok', data: { ok: 1 } })
    const res = await requestWithRetry({ url: '/x' }, {})
    expect(res).toEqual({ code: 0, message: 'ok', data: { ok: 1 } })
    expect(api.request).toHaveBeenCalledTimes(1)
  })

  it('✓ 在线起始但首次失败、网络恢复后第二次成功', async () => {
    let n = 0
    api.request.mockImplementation(() => {
      n++
      if (n === 1) return Promise.reject(new Error('net'))
      return Promise.resolve({ code: 0, message: 'ok', data: { ok: 1 } })
    })
    const res = await requestWithRetry({ url: '/x' }, { retries: 2, retryDelay: 1 })
    expect(res.data.ok).toBe(1)
    expect(n).toBe(2)
  })
})

describe('getOfflineState 对抗 - 离线错误对象形态', () => {
  it('✓ 离线错误对象携带 offline=true 标记且为 Error 实例', async () => {
    setOnline(false)
    const e = await requestWithRetry({ url: '/x' }, {}).catch((err) => err)
    expect(e).toBeInstanceOf(Error)
    expect(e).toMatchObject({ offline: true })
    expect(typeof e.message).toBe('string')
    setOnline(true)
    expect(getOfflineState()).toBe(false)
  })
})
