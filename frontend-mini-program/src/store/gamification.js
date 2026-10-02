/**
 * Gamification Store (FE-8 / OP-3)
 * - 持有中心页数据（level / streak / today_doubled / badges / milestones）
 * - 订阅后端 game_event（通过 @/utils/ws 的 game_event 分发）以驱动 OP-3 微动画
 *   具体播放由 GameFx 组件监听 fxQueue 完成，store 只负责事件入队与节流。
 */

import { defineStore } from 'pinia'
import { ref } from 'vue'
import { getCenter, getAchievements } from '@/api/gamification'
import { getCache, setCache } from '@/utils/cache'

const CENTER_CACHE_KEY = 'gamification_center'

export const useGamificationStore = defineStore('gamification', () => {
  const center = ref(getCache(CENTER_CACHE_KEY, null))
  const loading = ref(false)
  const error = ref(null)

  // OP-3：动画事件队列（game_event 子类型 → 触发对应微动画）。
  // 每个元素 { id, sub, data, ts }，由 GameFx 消费后移除。
  const fxQueue = ref([])
  let fxSeq = 0
  // 同类事件节流：避免短时间内重复刷屏（如连续投放多笔订单）。
  const lastFxAt = {}

  function setCenter(data) {
    center.value = data
    if (data) setCache(CENTER_CACHE_KEY, data)
  }

  async function loadCenter(force = false) {
    if (loading.value) return center.value
    loading.value = true
    error.value = null
    try {
      const data = await getCenter()
      setCenter(data)
      if (force) {
        // 强制刷新同时拉一次成就动态（保持数据新鲜）。
        await getAchievements().catch(() => null)
      }
      return data
    } catch (e) {
      error.value = e && e.message ? e.message : 'load failed'
      return null
    } finally {
      loading.value = false
    }
  }

  /**
   * 接收一个 game_event（来自 ws 分发），按子类型入队驱动 OP-3 动画。
   * @param {{ sub:string, data:Object }} evt
   */
  function pushFx(evt) {
    if (!evt || !evt.sub) return
    const now = Date.now()
    const last = lastFxAt[evt.sub] || 0
    // 同一子类型 800ms 内只保留一次，防刷屏。
    if (now - last < 800) {
      lastFxAt[evt.sub] = now
      return
    }
    lastFxAt[evt.sub] = now
    fxSeq += 1
    fxQueue.value = [
      ...fxQueue.value.slice(-9), // 最多保留 10 个 pending，防堆积
      { id: fxSeq, sub: evt.sub, data: evt.data || {}, ts: now },
    ]
  }

  /** GameFx 消费一个事件后调用，移除队首。 */
  function consumeFx(id) {
    fxQueue.value = fxQueue.value.filter((f) => f.id !== id)
  }

  return {
    center,
    loading,
    error,
    fxQueue,
    loadCenter,
    pushFx,
    consumeFx,
  }
})
