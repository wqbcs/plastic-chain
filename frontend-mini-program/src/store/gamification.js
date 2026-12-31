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
const PLANET_CACHE_KEY = 'gamification_planet'

export const useGamificationStore = defineStore('gamification', () => {
  const center = ref(getCache(CENTER_CACHE_KEY, null))
  // 星球解锁状态（GET /planets）。星球页要用，别的页也可能读「当前星球」。
  // 之前这里没有这个字段，而星球页却调了 setPlanetState —— 直接 TypeError，
  // 页面在渲染期又拿 state.planets 求值，于是整页白屏。缺 action 是缺功能，不是笔误。
  const planetState = ref(getCache(PLANET_CACHE_KEY, null))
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

  /** 写入星球解锁状态；planets 缺失时归一成空数组，别把 undefined 交给下游渲染。 */
  function setPlanetState(data) {
    const safe = data && typeof data === 'object' ? data : {}
    const normalized = {
      planets: Array.isArray(safe.planets) ? safe.planets : [],
      current_planet: safe.current_planet || '',
      next_planet_kg: Number(safe.next_planet_kg) || 0,
      total_unlocked: Number(safe.total_unlocked) || 0,
      user_id: safe.user_id || 0,
      // 累计减碳（可选）：后端 PlanetState 目前不带这个字段，缺了就是 null，
      // 让页面回落到游戏化中心的 level_progress_kg，而不是把 0 当成真值。
      current_carbon_kg: typeof safe.current_carbon_kg === 'number' ? safe.current_carbon_kg : null,
    }
    planetState.value = normalized
    setCache(PLANET_CACHE_KEY, normalized)
    return normalized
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
      // 只存 Error 对象：ErrorBoundary 对对象走兜底通用文案，不透出英文内部 message。
      error.value = e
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
    planetState,
    loading,
    error,
    fxQueue,
    loadCenter,
    setCenter,
    setPlanetState,
    pushFx,
    consumeFx,
  }
})
