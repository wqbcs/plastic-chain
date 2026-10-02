/**
 * Store - Pinia state management per Vant+Vue3 best practices
 * Reference: https://pinia.vuejs.org/
 */

import { defineStore } from 'pinia'
import { ref, onMounted } from 'vue'
import { getCache, setCache } from '@/utils/cache'

// 新手引导完成标记本地缓存 key（UX-1 ②：写入本地，二次进入不再弹）
const ONBOARDING_CACHE_KEY = 'onboarding_done'

export const useMainStore = defineStore('main', () => {
  const userInfo = ref({})
  const cards = ref([])
  const activities = ref([])
  const loadingFeed = ref(false)
  const showUserDrawer = ref(false)
  const totalRecycled = ref(0)

  // OP-2 网络状态：离线时驱动 OfflineTip 等组件（docs/R12-third-wave-ARCHITECTURE.md §6.9）。
  const offline = ref(typeof navigator !== 'undefined' ? !navigator.onLine : false)

  // P2 社交传播：当前登录用户 id 与专属邀请码，供分享落地路径使用。
  const userId = ref(null)
  const inviteCode = ref('')

  // UX-1：新手引导是否已完成（本地优先，后端 me.onboarded 可覆盖）
  const onboarded = ref(false)

  // UX-2：预选回收点（进入投放流程时按定位预选最近点置顶，持久化以便跨页复用）
  const preferredRecoveryPointId = ref(null)

  function setPreferredRecoveryPointId(id) {
    preferredRecoveryPointId.value = id == null ? null : Number(id)
  }

  function setUserId(id) {
    userId.value = id
  }
  function setInviteCode(code) {
    inviteCode.value = code || ''
  }

  function setOffline(value) {
    offline.value = Boolean(value)
  }

  /** 从本地缓存读取引导完成状态（冷启动即生效，断网也可判） */
  function loadOnboarding() {
    onboarded.value = getCache(ONBOARDING_CACHE_KEY, false) === true
  }

  /** 标记引导完成：写入内存态 + 本地缓存（三级缓存兜底），不抛异常 */
  function setOnboarded(value) {
    onboarded.value = Boolean(value)
    setCache(ONBOARDING_CACHE_KEY, onboarded.value)
  }

  async function init() {
    try {
      // api.getUserMe implementation would go here
    } catch (err) {
      console.error('Store initialization failed:', err)
    }
  }

  return {
    userInfo,
    cards,
    activities,
    loadingFeed,
    showUserDrawer,
    totalRecycled,
    userId,
    inviteCode,
    onboarded,
    preferredRecoveryPointId,
    offline,
    setPreferredRecoveryPointId,
    setUserId,
    setInviteCode,
    setOffline,
    loadOnboarding,
    setOnboarded,
    init
  }
})

// Export for usage in components/export default useMainStore()