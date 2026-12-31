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
import { unwrapPage } from '@/utils/page'
import {
  getNotifications,
  getNotificationStats,
  getNotificationSettings,
  getNotificationPreferences,
  updateNotificationPreference,
} from '@/api/notification'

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
      // 后端是 { items, pagination: { total } }。曾经读 data.list / data.total，
      // 字段名不存在 → 通知中心永远空、「没有更多了」同时出现，红点却还在。
      const pageData = unwrapPage(data)
      list.value = pageData.items
      total.value = pageData.total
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

  /** 拉取订阅目录 + 服务端偏好（首次访问设置页） */
  async function loadSettings() {
    if (settings.value) return settings.value
    let data
    try {
      data = await getNotificationSettings()
    } catch (e) {
      return null
    }
    // 坏响应（200 但 body 不符合契约）不进缓存，否则下次进页命中早退、加载失败常驻。
    if (!data || !Array.isArray(data.types)) {
      return null
    }
    settings.value = data

    const defaultOn = data.default_on !== false
    // 偏好以服务端为唯一事实来源；未出现的键回落目录默认开关，而不是硬编码开启。
    // 拉取失败时才退回本机缓存，且不伪造目录。
    try {
      const { preferences } = await getNotificationPreferences()
      const init = {}
      for (const t of data.types || []) {
        init[t.event_type] =
          preferences && preferences[t.event_type] !== undefined
            ? preferences[t.event_type]
            : defaultOn
      }
      subscriptions.value = init
      setCache(SUBS_CACHE_KEY, init)
    } catch (e) {
      if (!subscriptions.value) {
        const init = {}
        for (const t of data.types || []) init[t.event_type] = defaultOn
        subscriptions.value = init
        setCache(SUBS_CACHE_KEY, init)
      }
    }
    return settings.value
  }

  // 同类型在途的请求串行化：快速连点第二次切换直接忽略，避免第一次失败回滚
  // 整体覆盖第二次的乐观更新，导致服务端与界面状态相反。
  const pendingTypes = new Set()

  /** 切换某事件类型订阅开关（服务端持久化；失败时回滚本地状态） */
  async function toggleSubscription(eventType, on) {
    if (pendingTypes.has(eventType)) return
    const next = Boolean(on)
    const prev = subscriptions.value ? { ...subscriptions.value } : {}
    pendingTypes.add(eventType)
    subscriptions.value = { ...prev, [eventType]: next }
    setCache(SUBS_CACHE_KEY, subscriptions.value)
    try {
      await updateNotificationPreference(eventType, next)
    } catch (e) {
      // 不能假装保存成功：只回滚本次受影响的键，避免整体快照覆盖其它类型在途的乐观更新。
      const restored = { ...subscriptions.value }
      if (prev[eventType] === undefined) delete restored[eventType]
      else restored[eventType] = prev[eventType]
      subscriptions.value = restored
      setCache(SUBS_CACHE_KEY, restored)
      throw e
    } finally {
      pendingTypes.delete(eventType)
    }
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
