import { describe, it, expect, beforeEach } from 'vitest'
import { getVerifierToken, VERIFIER_SESSION_KEY } from '@/utils/verifierToken'
import { setCache } from '@/utils/cache'

/**
 * M 端令牌读取口：api/verifier.ts 与 store/verifier.js 之间的唯一信道。
 *
 * 守的是两件事：
 *   1) 令牌只从持久化缓存读（模块内存副本会在打包/HMR 时被切成多份而失联）；
 *   2) 缓存缺失、损坏、字段类型不对时一律返回空串，绝不把脏值塞进请求头。
 */
describe('getVerifierToken', () => {
  beforeEach(() => setCache(VERIFIER_SESSION_KEY, null))

  it('未登录时返回空串', () => {
    expect(getVerifierToken()).toBe('')
  })

  it('登录后从缓存读到令牌', () => {
    setCache(VERIFIER_SESSION_KEY, { token: 'm.abc.def', m_admin_id: 16, role: 'manager' })
    expect(getVerifierToken()).toBe('m.abc.def')
  })

  it('登出（清缓存）后立即失效', () => {
    setCache(VERIFIER_SESSION_KEY, { token: 'm.abc.def' })
    setCache(VERIFIER_SESSION_KEY, null)
    expect(getVerifierToken()).toBe('')
  })

  it('缓存里缺 token 或 token 不是字符串时返回空串', () => {
    setCache(VERIFIER_SESSION_KEY, { m_admin_id: 16 })
    expect(getVerifierToken()).toBe('')
    setCache(VERIFIER_SESSION_KEY, { token: 12345 })
    expect(getVerifierToken()).toBe('')
    setCache(VERIFIER_SESSION_KEY, { token: { nested: 'x' } })
    expect(getVerifierToken()).toBe('')
  })
})
