import { describe, it, expect, beforeEach, beforeAll, afterEach, vi } from 'vitest'

// setup.js 全局 mock 了 '@/api'，这里必须取真实模块
let api
beforeAll(async () => {
  api = (await vi.importActual('@/api')).default
})

function baseWx() {
  return {
    canIUse: vi.fn(() => true),
    setStorageSync: vi.fn(),
    getStorageSync: vi.fn(() => null),
    removeStorageSync: vi.fn(),
    reLaunch: vi.fn(),
    request: vi.fn(),
  }
}

beforeEach(() => {
  global.wx = baseWx()
  api._resetAuthState?.()
})

afterEach(() => {
  delete global.wx
})

/**
 * 背景：分享链接（/share/carbon/:token）是给人扫的，访问者不是本平台用户。
 * 默认请求通道遇到 401 会 refresh → 失败后 clearTokens + redirectToLogin，
 * 结果「别人发来一条过期链接」把路人踢到登录页。匿名通道必须：
 *   1. 不带 Authorization；
 *   2. 不发起 refresh（wx.request 只打一次）；
 *   3. 不回调 unauthorizedHandler。
 */
describe('匿名公开请求通道', () => {
  it('401 不刷新、不跳登录，原样抛给调用方', async () => {
    let requests = 0
    global.wx.request = vi.fn((opts) => {
      requests += 1
      opts.success?.({ statusCode: 401, data: { code: 40101, message: 'share token invalid' } })
    })
    const kicked = vi.fn()
    api.setUnauthorizedHandler(kicked)

    await expect(api.request({ url: '/share/carbon/deadbeef', anonymous: true })).rejects.toMatchObject({
      response: { status: 401 },
    })
    expect(requests).toBe(1)
    expect(kicked).not.toHaveBeenCalled()
    expect(global.wx.reLaunch).not.toHaveBeenCalled()

    api.setUnauthorizedHandler(null)
  })

  it('匿名请求不带 Authorization（即便本地已有令牌）', async () => {
    api.setAuthToken?.('c-user-token')
    let seen = null
    global.wx.request = vi.fn((opts) => {
      seen = opts.header || {}
      opts.success?.({ statusCode: 200, data: { code: 0, message: 'ok', data: { carbon_kg: 1 } } })
    })
    await api.request({ url: '/share/carbon/ok', anonymous: true })
    expect(seen?.Authorization).toBeUndefined()
  })

  it('非匿名请求仍保留原有 401 刷新语义（回归保护）', async () => {
    let call = 0
    global.wx.request = vi.fn((opts) => {
      call += 1
      if (call === 1) {
        opts.success?.({ statusCode: 401, data: { code: 40101, message: 'expired' } })
        return
      }
      if (call === 2) {
        // /auth/refresh 成功，换发新令牌
        opts.success?.({ statusCode: 200, data: { code: 0, message: 'ok', data: { access_token: 'new-token' } } })
        return
      }
      opts.success?.({ statusCode: 200, data: { code: 0, message: 'ok', data: { ok: true } } })
    })
    const env = await api.request({ url: '/carbon-accounts/me/impact' })
    expect(env.data).toEqual({ ok: true })
    expect(call).toBe(3)
  })
})
