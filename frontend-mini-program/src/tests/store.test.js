/**
 * store.test.js - 主 store 单测（onboarded 本地标记持久化）
 */
import { describe, it, expect, beforeEach } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'
import { useMainStore } from '@/store'

describe('useMainStore - onboarded 标记', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
  })

  it('✓ 默认 onboarded 为 false', () => {
    const s = useMainStore()
    expect(s.onboarded).toBe(false)
  })

  it('✓ setOnboarded(true) 写入内存态并落到本地缓存', () => {
    const s = useMainStore()
    s.setOnboarded(true)
    expect(s.onboarded).toBe(true)
    const raw = localStorage.getItem('plastic_chain_cache:onboarding_done')
    expect(raw).not.toBeNull()
    expect(JSON.parse(raw).v).toBe(true)
  })

  it('✓ loadOnboarding 从本地缓存恢复标记（二次进入不弹）', () => {
    const s1 = useMainStore()
    s1.setOnboarded(true)
    // 新 store 实例（模拟重新进入）
    const s2 = useMainStore()
    s2.loadOnboarding()
    expect(s2.onboarded).toBe(true)
  })

  it('✓ 后端覆盖：setOnboarded(false) 可复位', () => {
    const s = useMainStore()
    s.setOnboarded(true)
    s.setOnboarded(false)
    expect(s.onboarded).toBe(false)
  })
})
