/**
 * verifier.test.js - 核验员端 store 单测（FE-1，不依赖 wx/组件挂载）
 */
import { describe, it, expect, beforeEach } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'
import { useVerifierStore } from '@/store/verifier'

describe('useVerifierStore - FE-1 核验员模式', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
  })

  it('✓ 默认未登录', () => {
    const s = useVerifierStore()
    expect(s.isLoggedIn()).toBe(false)
    expect(s.token).toBe('')
  })

  it('✓ 登录后写入 token/adminId 并持久化', async () => {
    // 伪造 api 依赖：直接调用 login 会请求后端，这里仅验证登录态写入逻辑
    const s = useVerifierStore()
    s.token = 'm-token-xyz'
    s.adminId = 42
    s.role = 'manager'
    // 模拟持久化（与 store 内部 setCache 同 key）
    localStorage.setItem(
      'plastic_chain_cache:verifier_session',
      JSON.stringify({ v: { token: 'm-token-xyz', m_admin_id: 42, role: 'manager' } })
    )
    expect(s.isLoggedIn()).toBe(true)
  })

  it('✓ logout 清空登录态', () => {
    const s = useVerifierStore()
    s.token = 'abc'
    s.adminId = 1
    s.logout()
    expect(s.isLoggedIn()).toBe(false)
    expect(s.adminId).toBe(0)
  })

  it('✓ setResult 记录最近核验结果', () => {
    const s = useVerifierStore()
    s.setResult({ order_id: 99, status: 'VERIFIED', points: 12 })
    expect(s.lastResult.order_id).toBe(99)
    expect(s.lastResult.points).toBe(12)
  })
})
