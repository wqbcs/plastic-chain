/**
 * notification.test.js - 通知中心 store 单测（FE-3，不依赖 wx/组件挂载）
 */
import { describe, it, expect, beforeEach } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'
import { useNotificationStore } from '@/store/notification'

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

  it('✓ toggleSubscription 写入本地缓存（订阅开关持久化）', () => {
    const s = useNotificationStore()
    s.toggleSubscription('contest_start', false)
    const raw = localStorage.getItem('plastic_chain_cache:notify_subscriptions')
    expect(raw).not.toBeNull()
    expect(JSON.parse(raw).v.contest_start).toBe(false)
  })

  it('✓ pushRealtime 列表上限保护（最多 100 条）', () => {
    const s = useNotificationStore()
    for (let i = 1; i <= 120; i++) {
      s.pushRealtime({ id: i, is_read: false })
    }
    expect(s.list.length).toBe(100)
    expect(s.list[0].id).toBe(120) // 最新在头部
  })
})
