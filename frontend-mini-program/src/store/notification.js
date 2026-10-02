/**
 * notification.js - 通知中心状态（FE-3）
 * 管理：通知列表、红点未读计数、订阅开关（本地持久化）、实时推送接入。
 *
 * 实时推送（user:{id} 房间）：通过 utils/ws.js 的 NotifySocket 接入，
 * 收到新通知即插入列表头部并刷新红点；订阅开关本波仅客户端持久化（架构 §3.3 ②）。
 */
import { defineStore } from 'pinia'
import { ref } from 'vue'
import { getCache, setCache } from '@/utils/cache'
import { getNotifications, getNotificationStats } from '@/api/notification'

const UNREAD_CACHE_KEY = 'notify_unread_count'
const SUBS_CACHE_KEY = 'notify_subscriptions'

export const useNotificationStore = defineStore('notification', () => {
  const list = ref([]) // 通知列表（Notification[]）
  const total = ref(0) // 总数（分页）
  const unreadCount = ref(getCache(UNREAD_CACHE_KEY, 0))
  const loading = ref(false)
  const settings = ref(null) // 事件类型目录 { types, default_on }

  // 订阅开关：{ [event_type]: boolean }，本地持久化（本波无后端偏好表）
  const subscriptions = ref(getCache(SUBS_CACHE_KEY, null))

  /** 加载列表 + 同步红点（进入通知中心时调用） */
  async function loadList(page = 1, pageSize = 20) {
    loading.value = true
    try {
      const data = await getNotifications(page, pageSize)
      list.value = Array.isArray(data.list) ? data.list : []
      total.value = Number(data.total) || list.value.length
    } finally {
      loading.value = false
    }
  }

  /** 刷新红点计数（App 启动 / WS 推送后） */
  async function refreshStats() {
    try {
      const data = await getNotificationStats()
      unreadCount.value = Number(data.unread) || 0
      setCache(UNREAD_CACHE_KEY, unreadCount.value)
    } catch (e) {
      /* 静默：红点降级为上次缓存值 */
    }
  }

  /** 拉取订阅目录（首次访问设置页） */
  async function loadSettings() {
    if (settings.value) return settings.value
    try {
      const { fetchNotificationSettings } = await import('@/api/notification')
      const data = await fetchNotificationSettings()
      settings.value = data
      // 初始化默认订阅（若本地未存）
      if (!subscriptions.value && Array.isArray(data.types)) {
        const init = {}
        for (const t of data.types) init[t.event_type] = data.default_on !== false
        subscriptions.value = init
        setCache(SUBS_CACHE_KEY, init)
      }
    } catch (e) {
      /* 静默 */
    }
    return settings.value
  }

  /** 切换某事件类型订阅开关（本地持久化） */
  function toggleSubscription(eventType, on) {
    if (!subscriptions.value) subscriptions.value = {}
    subscriptions.value = { ...subscriptions.value, [eventType]: Boolean(on) }
    setCache(SUBS_CACHE_KEY, subscriptions.value)
  }

  /** 收到实时推送：插入头部 + 红点 +1 */
  function pushRealtime(item) {
    if (!item) return
    list.value = [item, ...list.value].slice(0, 100)
    total.value += 1
    unreadCount.value += 1
    setCache(UNREAD_CACHE_KEY, unreadCount.value)
  }

  /** 标记已读后的本地同步 */
  function applyRead(ids = []) {
    const set = new Set(ids.map(Number))
    let dec = 0
    list.value = list.value.map((n) => {
      if (set.has(Number(n.id)) && !n.is_read) {
        dec += 1
        return { ...n, is_read: true }
      }
      return n
    })
    if (dec > 0) {
      unreadCount.value = Math.max(0, unreadCount.value - dec)
      setCache(UNREAD_CACHE_KEY, unreadCount.value)
    }
  }

  function applyReadAll() {
    list.value = list.value.map((n) => ({ ...n, is_read: true }))
    unreadCount.value = 0
    setCache(UNREAD_CACHE_KEY, 0)
  }

  function reset() {
    list.value = []
    total.value = 0
    unreadCount.value = 0
    loading.value = false
  }

  return {
    list,
    total,
    unreadCount,
    loading,
    settings,
    subscriptions,
    loadList,
    refreshStats,
    loadSettings,
    toggleSubscription,
    pushRealtime,
    applyRead,
    applyReadAll,
    reset,
  }
})
