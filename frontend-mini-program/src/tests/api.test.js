import { describe, it, expect, beforeEach, beforeAll, vi, afterEach } from 'vitest'

// setup.js globally mocks '@/api' for component tests; load the REAL module here.
let api
beforeAll(async () => {
  api = (await vi.importActual('@/api')).default
})

// Build a wx.request mock that calls success(res) with the given {statusCode,data}.
// (wx.request treats any HTTP status as the success callback; network errors use fail.)
function setRequestResponder(responder) {
  global.wx.request = vi.fn((opts) => {
    const r = responder(opts)
    opts.success({ statusCode: r.statusCode, data: r.data })
  })
}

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

const OK_ENVELOPE = (data) => ({ code: 0, message: 'ok', data })

beforeEach(() => {
  global.wx = baseWx()
  api._resetAuthState()
  try {
    localStorage.clear()
  } catch (e) {
    /* 无 localStorage 环境忽略 */
  }
})

afterEach(() => {
  delete global.wx
})

describe('P0-4 Split-Token：令牌不落客户端存储', () => {
  it('登录成功后 access token 只进内存，不写任何本地存储', async () => {
    localStorage.clear()
    setRequestResponder(() => ({
      statusCode: 200,
      data: OK_ENVELOPE({ access_token: 'wa', user_id: 9, role: 'user' }),
    }))

    await api.wechatLogin('code123')

    expect(api.authToken.value).toBe('wa')
    expect(api.isLoggedIn()).toBe(true)
    // 关键断言：没有任何一处把令牌写进可被 XSS 读取的存储
    expect(global.wx.setStorageSync).not.toHaveBeenCalled()
    expect(localStorage.getItem('mini_program_auth')).toBeNull()
  })

  it('api 不再暴露 refresh token / 存储写入口（HttpOnly Cookie 对 JS 不可见）', () => {
    expect(api.refreshToken).toBeUndefined()
    expect(api.saveAuthToStorage).toBeUndefined()
  })

  it('bootstrap 会主动擦除迁移前遗留的明文令牌', async () => {
    localStorage.setItem(
      'mini_program_auth',
      JSON.stringify({ access_token: 'legacyA', refresh_token: 'legacyLeak' })
    )
    setRequestResponder(() => ({ statusCode: 401, data: { code: 2002 } }))

    const loggedIn = await api.bootstrap()

    expect(loggedIn).toBe(false)
    expect(localStorage.getItem('mini_program_auth')).toBeNull()
    expect(global.wx.removeStorageSync).toHaveBeenCalled()
  })
})

describe('P0-4 bootstrap：Cookie 静默换发', () => {
  it('Cookie 有效时静默换发 access token 并判定为已登录', async () => {
    let refreshBody
    let withCred
    setRequestResponder((opts) => {
      if (opts.url.includes('/auth/refresh')) {
        refreshBody = opts.data
        withCred = opts.withCredentials
        return { statusCode: 200, data: OK_ENVELOPE({ access_token: 'bootA' }) }
      }
      return { statusCode: 200, data: OK_ENVELOPE({}) }
    })

    const loggedIn = await api.bootstrap()

    expect(loggedIn).toBe(true)
    expect(api.authToken.value).toBe('bootA')
    // 请求体绝不能携带 refresh token —— 它只存在于 HttpOnly Cookie 中
    expect(JSON.stringify(refreshBody || {})).not.toContain('refresh_token')
    expect(withCred).toBe(true)
  })

  it('未登录（换发 401）时安静返回 false，不抛错不跳转', async () => {
    setRequestResponder(() => ({ statusCode: 401, data: { code: 2002 } }))

    await expect(api.bootstrap()).resolves.toBe(false)
    expect(api.authToken.value).toBe('')
    expect(global.wx.reLaunch).not.toHaveBeenCalled()
  })

  it('幂等 + 并发去重：多次调用只打一次 /auth/refresh', async () => {
    setRequestResponder(() => ({
      statusCode: 200,
      data: OK_ENVELOPE({ access_token: 'onceA' }),
    }))

    const [a, b] = await Promise.all([api.bootstrap(), api.bootstrap()])
    await api.bootstrap() // 第三次走缓存

    expect(a).toBe(true)
    expect(b).toBe(true)
    expect(global.wx.request).toHaveBeenCalledTimes(1)
  })

  it('force=true 时忽略缓存强制重新换发', async () => {
    let n = 0
    setRequestResponder(() => {
      n++
      return { statusCode: 200, data: OK_ENVELOPE({ access_token: `A${n}` }) }
    })

    await api.bootstrap()
    await api.bootstrap(true)

    expect(global.wx.request).toHaveBeenCalledTimes(2)
    expect(api.authToken.value).toBe('A2')
  })
})

describe('P0-4 fetch 传输层：credentials 必须为 include', () => {
  it('无 wx 环境下走 fetch，且携带 Cookie 凭证', async () => {
    delete global.wx
    const originalFetch = global.fetch
    const calls = []
    global.fetch = vi.fn((url, init) => {
      calls.push({ url, init })
      return Promise.resolve({
        ok: true,
        json: () => Promise.resolve(OK_ENVELOPE({ access_token: 'fetchA' })),
      })
    })

    const loggedIn = await api.bootstrap()

    expect(loggedIn).toBe(true)
    expect(calls[0].url).toContain('/auth/refresh')
    // 不带 credentials:'include' 浏览器就不会发送 HttpOnly Cookie，换发必然失败
    expect(calls[0].init.credentials).toBe('include')
    expect(calls[0].init.body).toBe('{}')

    global.fetch = originalFetch
  })
})

describe('主动换发 refreshTokens', () => {
  it('返回新的 access token', async () => {
    setRequestResponder(() => ({
      statusCode: 200,
      data: OK_ENVELOPE({ access_token: 'manualA' }),
    }))
    const r = await api.refreshTokens()
    expect(r.access_token).toBe('manualA')
    expect(r.token).toBe('manualA')
    expect(r.refresh_token).toBeUndefined()
  })
})

describe('正常请求（200）', () => {
  it('携带 Authorization 并返回 data 负载', async () => {
    let authHeader = null
    setRequestResponder((opts) => {
      authHeader = opts.header && opts.header['Authorization']
      return { statusCode: 200, data: OK_ENVELOPE({ id: 7 }) }
    })
    api.authToken.value = 'tok123'
    const data = await api.getUserMe()
    expect(data).toEqual({ id: 7 })
    expect(authHeader).toBe('Bearer tok123')
  })
})

describe('401 单飞刷新 + 重放', () => {
  it('401 -> 刷新 -> 重放成功，且重放带新 token', async () => {
    api.authToken.value = 'oldA'

    let getMeCount = 0
    setRequestResponder((opts) => {
      if (opts.url.includes('/auth/refresh')) {
        return { statusCode: 200, data: OK_ENVELOPE({ access_token: 'newA', refresh_token: 'newR' }) }
      }
      if (opts.url.includes('/users/me')) {
        getMeCount++
        if (getMeCount === 1) return { statusCode: 401, data: { code: 2002 } }
        return { statusCode: 200, data: OK_ENVELOPE({ id: 1 }) }
      }
      return { statusCode: 200, data: OK_ENVELOPE({}) }
    })

    const data = await api.getUserMe()
    expect(data).toEqual({ id: 1 })
    // 第一次 401 + 刷新 + 重放 = 3 次请求
    expect(global.wx.request).toHaveBeenCalledTimes(3)
    // 重放使用新 token
    const replayCall = global.wx.request.mock.calls[2][0]
    expect(replayCall.header['Authorization']).toBe('Bearer newA')
    expect(api.authToken.value).toBe('newA')
    // 换发请求不得携带 refresh token（它只在 HttpOnly Cookie 里）
    const refreshCall = global.wx.request.mock.calls.find((c) =>
      c[0].url.includes('/auth/refresh')
    )
    expect(JSON.stringify(refreshCall[0].data || {})).not.toContain('refresh_token')
  })

  it('并发 401 只触发一次刷新，其余排队后统一重放', async () => {
    api.authToken.value = 'oldA'

    let getMeCount = 0
    setRequestResponder((opts) => {
      if (opts.url.includes('/auth/refresh')) {
        return { statusCode: 200, data: OK_ENVELOPE({ access_token: 'newA', refresh_token: 'newR' }) }
      }
      if (opts.url.includes('/users/me')) {
        getMeCount++
        if (getMeCount <= 2) return { statusCode: 401, data: { code: 2002 } }
        return { statusCode: 200, data: OK_ENVELOPE({ id: 1 }) }
      }
      return { statusCode: 200, data: OK_ENVELOPE({}) }
    })

    const [r1, r2] = await Promise.all([api.getUserMe(), api.getUserMe()])
    expect(r1).toEqual({ id: 1 })
    expect(r2).toEqual({ id: 1 })
    // 2 次 401 + 1 次刷新 + 2 次重放 = 5 次
    expect(global.wx.request).toHaveBeenCalledTimes(5)
    expect(api.authToken.value).toBe('newA')
  })
})

describe('刷新失败 -> 清空 + 跳转登录', () => {
  it('刷新接口返回错误时清空 token 并 reLaunch', async () => {
    api.authToken.value = 'oldA'

    setRequestResponder((opts) => {
      if (opts.url.includes('/auth/refresh')) {
        // 刷新失败：业务码非 0
        return { statusCode: 200, data: { code: 2004, message: 'invalid refresh token', data: null } }
      }
      if (opts.url.includes('/users/me')) {
        return { statusCode: 401, data: { code: 2002 } }
      }
      return { statusCode: 200, data: OK_ENVELOPE({}) }
    })

    await expect(api.getUserMe()).rejects.toBeTruthy()
    expect(api.authToken.value).toBe('')
    expect(api.isLoggedIn()).toBe(false)
    expect(global.wx.reLaunch).toHaveBeenCalled()
  })
})

describe('logout 撤销服务端会话 + 清空', () => {
  it('携带 access token 调 /auth/logout 并清空内存态', async () => {
    api.authToken.value = 'a'

    let logoutUrl = null
    let logoutAuth = null
    setRequestResponder((opts) => {
      if (opts.url.includes('/auth/logout')) {
        logoutUrl = opts.url
        logoutAuth = opts.header && opts.header['Authorization']
        return { statusCode: 200, data: OK_ENVELOPE({}) }
      }
      return { statusCode: 200, data: OK_ENVELOPE({}) }
    })

    await api.logout()
    expect(logoutUrl).toContain('/auth/logout')
    expect(logoutAuth).toBe('Bearer a')
    expect(api.authToken.value).toBe('')
    expect(api.isLoggedIn()).toBe(false)
  })

  it('即便无内存 token 也必须请求服务端清 Cookie（否则刷新页面会被重新登入）', async () => {
    let hit = false
    setRequestResponder((opts) => {
      if (opts.url.includes('/auth/logout')) hit = true
      return { statusCode: 200, data: OK_ENVELOPE({}) }
    })

    await api.logout()
    expect(hit).toBe(true)
  })

  it('登出后 bootstrap 不再发起换发请求', async () => {
    setRequestResponder(() => ({ statusCode: 200, data: OK_ENVELOPE({}) }))
    await api.logout()
    const callsAfterLogout = global.wx.request.mock.calls.length

    await expect(api.bootstrap()).resolves.toBe(false)
    expect(global.wx.request).toHaveBeenCalledTimes(callsAfterLogout)
  })
})

describe('全量业务接口冒烟（覆盖函数体）', () => {
  it('所有数据接口在 200 下返回 data', async () => {
    setRequestResponder(() => ({ statusCode: 200, data: OK_ENVELOPE({ ok: true }) }))
    api.authToken.value = 'tok'
    const results = await Promise.all([
      api.getUserMe(),
      api.recognizeImage({ image: 'x' }),
      api.uploadImage('file'),
      api.submitRecyclingOrder({ a: 1 }),
      api.listRecyclingOrders(),
      api.verifyRecyclingOrder(1, {}),
      api.getSourceProduct('P1'),
      api.generateSharePoster(1),
      api.listExchangeItems(),
      api.getExchangeItem(1),
      api.createExchangeOrder({}),
      api.listExchangeOrders(),
      api.confirmPickup(1, 'code'),
      api.getCarbonAccount(),
      api.listPointsTransactions(),
      api.getRecoveryPoints(1, 2),
      api.getRecentFeed(),
      api.submitReturnOrder({}),
      api.getLeaderboard('points', 50),
      api.getChallenges(),
      api.getChallengeProgress(1),
      api.getBadges(),
      api.bindInvite('CODE'),
      api.getInviteStats(),
    ])
    results.forEach((r) => expect(r).toEqual({ ok: true }))
  })

  it('wechatLogin 只写内存 access token', async () => {
    setRequestResponder((opts) => {
      if (opts.url.includes('/auth/wechat-login')) {
        return { statusCode: 200, data: OK_ENVELOPE({ access_token: 'wa', user_id: 9 }) }
      }
      return { statusCode: 200, data: OK_ENVELOPE({}) }
    })
    const data = await api.wechatLogin('code123')
    expect(data.access_token).toBe('wa')
    expect(api.authToken.value).toBe('wa')
  })

  it('wechatLogin 业务码非 0 时抛出信封', async () => {
    setRequestResponder(() => ({
      statusCode: 200,
      data: { code: 1001, message: 'invalid code', data: null },
    }))
    await expect(api.wechatLogin('bad')).rejects.toMatchObject({ code: 1001 })
    expect(api.isLoggedIn()).toBe(false)
  })
})
