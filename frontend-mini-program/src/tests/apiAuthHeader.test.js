import { describe, it, expect, beforeEach, vi, afterEach } from 'vitest'

// tests/setup.js 会全局 mock '@/api'（大多数页面测试只需要桩）。
// 这里测的正是真实请求层怎么拼 header，必须先把桩拆掉。
vi.unmock('@/api')

import api from '@/api'
import { verifyDelivery, listPendingOrders } from '@/api/verifier'
import { setCache } from '@/utils/cache'
import { VERIFIER_SESSION_KEY } from '@/utils/verifierToken'

/**
 * 鉴权头归属：C 端令牌 vs M 端（核验员）令牌。
 *
 * 这一组测试守的是一个线上级事故的根因：
 *   `request()` 会把传入的选项**重建**成新对象，只挑几个字段复制；
 *   `preserveAuthorization` 一旦漏传，M 端请求就会被 C 端令牌逻辑覆盖或删除 Authorization，
 *   于是回收员端所有 /m/* 请求都变成 401，而用 curl 直打接口的 e2e 全绿、看不出问题。
 * 所以这里从「请求真正发出去的 header」倒着验证，而不是只看函数内部。
 */

let fetchMock

beforeEach(() => {
  fetchMock = vi.fn(async () => ({ ok: true, status: 200, json: async () => ({ code: 0, data: {} }) }))
  vi.stubGlobal('fetch', fetchMock)
})

afterEach(() => {
  vi.unstubAllGlobals()
})

function sentHeaders(callIndex = 0) {
  const init = fetchMock.mock.calls[callIndex][1]
  return init && init.headers ? init.headers : {}
}

describe('api.request 的 Authorization 归属', () => {
  it('C 端未登录时默认不带 Authorization', async () => {
    await api.request({ url: '/ping' })
    expect(sentHeaders().Authorization).toBeUndefined()
  })

  it('preserveAuthorization 时保留调用方自带的 M 端令牌，不被删除也不被覆盖', async () => {
    await api.request({
      url: '/m/ping',
      method: 'POST',
      data: {},
      header: { Authorization: 'Bearer M-TOKEN' },
      preserveAuthorization: true,
    })
    expect(sentHeaders().Authorization).toBe('Bearer M-TOKEN')
  })

  it('preserveAuthorization 时 C 端有令牌也不得覆盖', async () => {
    await api.request({
      url: '/m/ping',
      method: 'POST',
      data: {},
      header: { Authorization: 'Bearer M-TOKEN' },
      preserveAuthorization: true,
    })
    expect(sentHeaders().Authorization).toBe('Bearer M-TOKEN')
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })
})

describe('listPendingOrders（点位待核验队列）', () => {
  it('GET 也带核验员令牌，并只传分页参数（点位由服务端从令牌推出）', async () => {
    fetchMock.mockImplementation(async () => ({
      ok: true,
      status: 200,
      json: async () => ({ code: 0, data: { orders: [], total: 0, page: 1, page_size: 20 } }),
    }))
    setCache(VERIFIER_SESSION_KEY, { token: 'm-cached-token', m_admin_id: 16, role: 'manager' })
    const page = await listPendingOrders(2, 30)
    expect(sentHeaders().Authorization).toBe('Bearer m-cached-token')
    expect(page.total).toBe(0)
    const url = fetchMock.mock.calls[0][0]
    expect(url).toContain('/m/pending-orders')
    expect(url).toContain('page=2')
    expect(url).toContain('page_size=30')
    // 不允许前端指定点位：传了就等于让任意核验员读别人点位的队列。
    expect(url).not.toContain('recovery_point_id')
  })
})

describe('verifyDelivery（M 端核销）', () => {
  it('自动带上核验员缓存的令牌', async () => {
    setCache(VERIFIER_SESSION_KEY, { token: 'm-cached-token', m_admin_id: 16, role: 'manager' })
    await verifyDelivery('123456').catch(() => {})
    expect(sentHeaders().Authorization).toBe('Bearer m-cached-token')
  })

  it('未登录时不带 Authorization，让后端 401 触发重新登录', async () => {
    setCache(VERIFIER_SESSION_KEY, null)
    await verifyDelivery('123456').catch(() => {})
    expect(sentHeaders().Authorization).toBeUndefined()
  })
})
