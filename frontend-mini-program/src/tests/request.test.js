/**
 * request.test.js - OP-2 统一请求封装单测
 *   - 离线（navigator.onLine=false）立即抛 offline 并触发 onOffline
 *   - 网络错误按指数退避重试，最终抛出并触发 onError
 *   - 中途成功则停止重试
 *   - getOfflineState 反映 navigator.onLine
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'

// 以可控的默认导出覆盖全局 setup 中的 @/api mock（request.js 用默认导入 api.request）。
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

describe('requestWithRetry - 离线', () => {
  it('✓ 离线时立即抛出 offline 错误并触发 onOffline', async () => {
    setOnline(false)
    const onOffline = vi.fn()
    await expect(requestWithRetry({ url: '/x' }, { onOffline })).rejects.toMatchObject({ offline: true })
    expect(onOffline).toHaveBeenCalledTimes(1)
    // 离线时根本不发请求。
    expect(api.request).not.toHaveBeenCalled()
  })
})

describe('requestWithRetry - 重试退避', () => {
  it('✓ 网络错误按指数退避重试至上限后抛出，并触发 onError', async () => {
    api.request.mockRejectedValue(new Error('net'))
    const onError = vi.fn()
    await expect(
      requestWithRetry({ url: '/x' }, { retries: 2, retryDelay: 1, onError })
    ).rejects.toThrow()
    // 首次 + 2 次重试 = 3 次请求。
    expect(api.request).toHaveBeenCalledTimes(3)
    expect(onError).toHaveBeenCalled()
  })

  it('✓ 中途成功则停止重试', async () => {
    api.request.mockRejectedValueOnce(new Error('net'))
    api.request.mockResolvedValueOnce({ code: 0, message: 'ok', data: { ok: 1 } })
    const res = await requestWithRetry({ url: '/x' }, { retries: 2, retryDelay: 1 })
    expect(res).toEqual({ code: 0, message: 'ok', data: { ok: 1 } })
    expect(api.request).toHaveBeenCalledTimes(2)
  })

  it('✓ 重试过程中转为离线则抛 offline 错误', async () => {
    api.request.mockRejectedValueOnce(new Error('net'))
    // 第二次进入循环前把网络置为离线。
    api.request.mockImplementationOnce(() => {
      setOnline(false)
      return Promise.reject(new Error('net'))
    })
    const onOffline = vi.fn()
    await expect(
      requestWithRetry({ url: '/x' }, { retries: 2, retryDelay: 1, onOffline })
    ).rejects.toMatchObject({ offline: true })
    expect(onOffline).toHaveBeenCalled()
  })
})

describe('getOfflineState', () => {
  it('✓ 反映 navigator.onLine', () => {
    setOnline(false)
    expect(getOfflineState()).toBe(true)
    setOnline(true)
    expect(getOfflineState()).toBe(false)
  })
})
