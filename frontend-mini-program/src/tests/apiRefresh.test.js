import { describe, it, expect, beforeEach, beforeAll, vi, afterEach } from 'vitest'

// setup.js 全局 mock 了 '@/api'，这里必须取真实模块。
let api
beforeAll(async () => {
  api = (await vi.importActual('@/api')).default
})

const OK = (data) => ({ code: 0, message: 'ok', data })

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

// 背景：实测「登录后在 11 个页面连续整页访问 → 被踢回登录页」。
// 原因是换发遇到 429（限流）时，前端把它当成「登录已失效」：清 token + 跳登录。
// 429 只是「现在太频繁」，HttpOnly 刷新令牌仍然有效，下一次请求就能恢复。
describe('换发失败的分流：限流不是登录过期', () => {
  it('429 不清登录态、不跳登录页', async () => {
    let call = 0
    global.wx.request = vi.fn((opts) => {
      call += 1
      if (call === 1) {
        // 登录成功
        return opts.success({ statusCode: 200, data: OK({ access_token: 'tok-1', user_id: 1, role: 'user' }) })
      }
      if (call === 2) {
        // 业务请求：access token 过期
        return opts.success({ statusCode: 401, data: { code: 40100, message: 'expired', data: null } })
      }
      // 换发：被限流
      return opts.success({ statusCode: 429, data: { code: 42900, message: 'too many', data: null } })
    })

    await api.wechatLogin('code')
    await expect(api.getUserMe()).rejects.toBeTruthy()

    expect(global.wx.reLaunch).not.toHaveBeenCalled()
    expect(api.isLoggedIn()).toBe(true)
  })

  it('401 才是登录过期：清 token 并跳登录页', async () => {
    let call = 0
    global.wx.request = vi.fn((opts) => {
      call += 1
      if (call === 1) return opts.success({ statusCode: 200, data: OK({ access_token: 'tok-2', user_id: 1, role: 'user' }) })
      if (call === 2) return opts.success({ statusCode: 401, data: { code: 40100, message: 'expired', data: null } })
      return opts.success({ statusCode: 401, data: { code: 40101, message: 'invalid refresh', data: null } })
    })

    await api.wechatLogin('code')
    await expect(api.getUserMe()).rejects.toBeTruthy()

    expect(global.wx.reLaunch).toHaveBeenCalled()
    expect(api.isLoggedIn()).toBe(false)
  })

  it('断网（status 0）同样不当作登录过期', async () => {
    let call = 0
    global.wx.request = vi.fn((opts) => {
      call += 1
      if (call === 1) return opts.success({ statusCode: 200, data: OK({ access_token: 'tok-3', user_id: 1, role: 'user' }) })
      if (call === 2) return opts.success({ statusCode: 401, data: { code: 40100, message: 'expired', data: null } })
      return opts.fail({ errMsg: 'request:fail timeout' })
    })

    await api.wechatLogin('code')
    await expect(api.getUserMe()).rejects.toBeTruthy()

    expect(global.wx.reLaunch).not.toHaveBeenCalled()
    expect(api.isLoggedIn()).toBe(true)
  })
  it('HTTP 200 但业务码非 0（刷新令牌被判无效）仍要清登录态', async () => {
    let call = 0
    global.wx.request = vi.fn((opts) => {
      call += 1
      if (call === 1) return opts.success({ statusCode: 200, data: OK({ access_token: 'tok-4', user_id: 1, role: 'user' }) })
      if (call === 2) return opts.success({ statusCode: 401, data: { code: 40100, message: 'expired', data: null } })
      // 统一信封形态：HTTP 200 + code 2004 = 服务端明确否掉这次换发
      return opts.success({ statusCode: 200, data: { code: 2004, message: 'invalid refresh token', data: null } })
    })

    await api.wechatLogin('code')
    await expect(api.getUserMe()).rejects.toBeTruthy()

    expect(global.wx.reLaunch).toHaveBeenCalled()
    expect(api.isLoggedIn()).toBe(false)
  })
})

describe('isCredentialInvalid', () => {
  it('只有 401/403 算凭据不可用', () => {
    const err = (status) => Object.assign(new Error('x'), { response: { status, data: null } })
    expect(api.isCredentialInvalid(err(401))).toBe(true)
    expect(api.isCredentialInvalid(err(403))).toBe(true)
    expect(api.isCredentialInvalid(err(429))).toBe(false)
    expect(api.isCredentialInvalid(err(500))).toBe(false)
    expect(api.isCredentialInvalid(err(0))).toBe(false)
    expect(api.isCredentialInvalid(new Error('no response'))).toBe(false)
  })
})
