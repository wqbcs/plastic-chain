/**
 * verifier.js - 核验员端状态（FE-1，独立于 C 端用户态）
 * 管理 M 端登录态（token / m_admin_id / 回收点）、最近核验记录。
 * 持久化到独立 storage key，避免与 C 端 auth token 混淆。
 */
import { defineStore } from 'pinia'
import { ref } from 'vue'
import { getCache, setCache } from '@/utils/cache'
import { mLogin } from '@/api/verifier'

const VERIFIER_CACHE_KEY = 'verifier_session'

export const useVerifierStore = defineStore('verifier', () => {
  const token = ref(getCache(VERIFIER_CACHE_KEY, null)?.token || '')
  const adminId = ref(getCache(VERIFIER_CACHE_KEY, null)?.m_admin_id || 0)
  const role = ref(getCache(VERIFIER_CACHE_KEY, null)?.role || '')
  const recoveryPointId = ref(getCache(VERIFIER_CACHE_KEY, null)?.recovery_point_id || 0)
  const recoveryPointName = ref(getCache(VERIFIER_CACHE_KEY, null)?.recovery_point_name || '')
  // 点位状态（ACTIVE / INACTIVE）。停用点位的核验员仍可登录结清存量订单，
  // 但界面必须明确「只处理存量、不要再收新料」，否则停用只是后台的一个标签。
  const recoveryPointStatus = ref(
    getCache(VERIFIER_CACHE_KEY, null)?.recovery_point_status || 'ACTIVE'
  )
  const loading = ref(false)
  const lastResult = ref(null) // 最近一次核验结果（用于结果页展示）

  /** M 端登录 */
  async function login(phone, password) {
    loading.value = true
    try {
      const data = await mLogin(phone, password)
      token.value = data.token || ''
      adminId.value = Number(data.m_admin_id) || 0
      role.value = data.role || 'manager'
      recoveryPointId.value = Number(data.recovery_point_id) || 0
      recoveryPointName.value = data.recovery_point_name || ''
      recoveryPointStatus.value = String(data.recovery_point_status || 'ACTIVE').toUpperCase()
      setCache(VERIFIER_CACHE_KEY, {
        token: token.value,
        m_admin_id: adminId.value,
        role: role.value,
        recovery_point_id: recoveryPointId.value,
        recovery_point_name: recoveryPointName.value,
        recovery_point_status: recoveryPointStatus.value,
      })
      return data
    } finally {
      loading.value = false
    }
  }

  function setResult(result) {
    lastResult.value = result
  }

  function logout() {
    token.value = ''
    adminId.value = 0
    role.value = ''
    recoveryPointId.value = 0
    recoveryPointName.value = ''
    recoveryPointStatus.value = 'ACTIVE'
    lastResult.value = null
    setCache(VERIFIER_CACHE_KEY, null)
  }

  function isLoggedIn() {
    return Boolean(token.value)
  }

  return {
    token,
    adminId,
    role,
    recoveryPointId,
    recoveryPointName,
    recoveryPointStatus,
    loading,
    lastResult,
    login,
    setResult,
    logout,
    isLoggedIn,
  }
})
