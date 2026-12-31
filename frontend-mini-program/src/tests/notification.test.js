/**
 * notification.test.js - 通知中心 store 单测（FE-3，不依赖 wx/组件挂载）
 */
import { describe, it, expect, beforeEach, vi } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'
import { useNotificationStore } from '@/store/notification'

vi.mock('@/api/notification', () => ({
  getNotifications: vi.fn(),
  getNotificationStats: vi.fn(),
  getNotificationSettings: vi.fn(),
  getNotificationPreferences: vi.fn(),
  updateNotificationPreference: vi.fn().mockResolvedValue({ ok: true }),
}))

describe('useNotificationStore - FE-3 通知中心', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
  })

  it('✓ 默认未读计数为 0', () => {
    const s = useNotificationStore()
    expect(s.unreadCount).toBe(0)
    expect(Array.isArray(s.list)).toBe(true)
  })

  it('✓ pushRealtime 将新通知插入头部并红点 +1', () => {
    const s = useNotificationStore()
    s.pushRealtime({ id: 1, title: '核验通过', event_type: 'verify_pass', is_read: false })
    expect(s.list).toHaveLength(1)
    expect(s.list[0].id).toBe(1)
    expect(s.unreadCount).toBe(1)
  })

  it('✓ applyRead 标记单条已读并扣减红点', () => {
    const s = useNotificationStore()
    s.pushRealtime({ id: 1, is_read: false })
    s.pushRealtime({ id: 2, is_read: false })
    expect(s.unreadCount).toBe(2)
    s.applyRead([1])
    expect(s.unreadCount).toBe(1)
    expect(s.list.find((n) => n.id === 1).is_read).toBe(true)
  })

  it('✓ applyReadAll 清空所有未读红点', () => {
    const s = useNotificationStore()
    s.pushRealtime({ id: 1, is_read: false })
    s.pushRealtime({ id: 2, is_read: false })
    s.applyReadAll()
    expect(s.unreadCount).toBe(0)
    expect(s.list.every((n) => n.is_read)).toBe(true)
  })

  it('✓ toggleSubscription 写入本地缓存并由服务端持久化', async () => {
    const s = useNotificationStore()
    await s.toggleSubscription('planet_unlock', false)
    const raw = localStorage.getItem('plastic_chain_cache:notify_subscriptions')
    expect(raw).not.toBeNull()
    expect(JSON.parse(raw).v.planet_unlock).toBe(false)
  })

  it('✓ toggleSubscription 服务端保存失败时回滚本地值', async () => {
    const api = await import('@/api/notification')
    api.updateNotificationPreference.mockRejectedValueOnce(new Error('network'))
    const s = useNotificationStore()
    await expect(s.toggleSubscription('verify_pass', false)).rejects.toThrow('network')
    expect(s.subscriptions.verify_pass).toBeUndefined()
  })

  it('✓ pushRealtime 列表上限保护（最多 100 条）', () => {
    const s = useNotificationStore()
    for (let i = 1; i <= 120; i++) {
      s.pushRealtime({ id: i, is_read: false })
    }
    expect(s.list.length).toBe(100)
    expect(s.list[0].id).toBe(120) // 最新在头部
  })

  it('✓ loadSettings 拒绝不符合契约的目录响应，且不落缓存', async () => {
    const api = await import('@/api/notification')
    api.getNotificationSettings.mockResolvedValueOnce({ types: 'not-an-array' })
    const s = useNotificationStore()
    expect(await s.loadSettings()).toBeNull()
    expect(s.settings).toBeNull()
  })

  it('✓ loadSettings 偏好缺键回落目录 default_on=false，不硬编码开启', async () => {
    const api = await import('@/api/notification')
    api.getNotificationSettings.mockResolvedValueOnce({
      types: [{ event_type: 'verify_pass', label: '核验通过' }],
      default_on: false,
    })
    api.getNotificationPreferences.mockResolvedValueOnce({ preferences: {} })
    const s = useNotificationStore()
    await s.loadSettings()
    expect(s.subscriptions.verify_pass).toBe(false)
  })

  it('✓ loadSettings 显式偏好覆盖目录默认开关', async () => {
    const api = await import('@/api/notification')
    api.getNotificationSettings.mockResolvedValueOnce({
      types: [{ event_type: 'verify_pass', label: '核验通过' }],
      default_on: false,
    })
    api.getNotificationPreferences.mockResolvedValueOnce({ preferences: { verify_pass: true } })
    const s = useNotificationStore()
    await s.loadSettings()
    expect(s.subscriptions.verify_pass).toBe(true)
  })

  it('✓ 同类型在途期间重复切换被忽略，回滚不会互相覆盖', async () => {
    const api = await import('@/api/notification')
    let resolvePref
    api.updateNotificationPreference.mockImplementationOnce(
      () => new Promise((r) => { resolvePref = r })
    )
    const s = useNotificationStore()
    const first = s.toggleSubscription('verify_pass', false)
    const second = s.toggleSubscription('verify_pass', true)
    await expect(second).resolves.toBeUndefined() // 第二次在途期间被忽略
    resolvePref({ ok: true })
    await first
    expect(s.subscriptions.verify_pass).toBe(false)
  })

  it('✓ 跨类型并发：A 失败只回滚 A，保留 B 的乐观更新', async () => {
    const api = await import('@/api/notification')
    let calls = 0
    api.updateNotificationPreference.mockImplementation(() => {
      calls += 1
      return calls === 1 ? Promise.reject(new Error('net-a')) : Promise.resolve({ ok: true })
    })
    const s = useNotificationStore()
    const pA = s.toggleSubscription('verify_pass', false)
    const pB = s.toggleSubscription('planet_unlock', true)
    await expect(pA).rejects.toThrow('net-a')
    await pB
    expect(s.subscriptions.verify_pass).toBeUndefined()
    expect(s.subscriptions.planet_unlock).toBe(true)
  })
})
