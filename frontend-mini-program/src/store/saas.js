/**
 * SaaS 订阅管理 Store (S75/S77)
 * - 租户套餐订阅状态
 * - 配额使用情况（API调用/护照生成）
 * - 账单快照与发票
 * - 合作伙伴推荐追踪
 *
 * 端点：
 * - GET /api/v1/saas/plans - 套餐列表
 * - GET /api/v1/saas/subscription - 当前订阅
 * - POST /api/v1/saas/subscription/subscribe - 订阅
 * - POST /api/v1/saas/subscription/cancel - 取消
 * - POST /api/v1/saas/subscription/upgrade - 升级
 * - GET /api/v1/saas/billing/snapshots - 账单快照
 * - GET /api/v1/saas/partnerships - 合作伙伴
 */

import { defineStore } from 'pinia'
import { ref } from 'vue'
import {
  listPlans,
  getSubscription,
  subscribePlan,
  cancelSubscription,
  upgradeSubscription,
  listBillingSnapshots,
  listPartnerships,
} from '@/api/saas_billing'

const SUBSCRIPTION_CACHE_KEY = 'saas_subscription'
const PLANS_CACHE_KEY = 'saas_plans'

export const useSaaSSubscriptionStore = defineStore('saas_subscription', () => {
  // 套餐列表
  const plans = ref([])
  const plansLoading = ref(false)

  // 当前订阅
  const subscription = ref(null)
  const subscriptionLoading = ref(false)

  // 配额状态
  const quotaStatus = ref({
    api_calls: { used: 0, limit: 10000, percentage: 0 },
    passports: { used: 0, limit: 1000, percentage: 0 },
    status: 'normal', // normal | warning | exceeded
  })

  // 账单快照
  const billingSnapshots = ref([])
  const billingLoading = ref(false)

  // 合作伙伴列表
  const partnerships = ref([])
  const partnershipsLoading = ref(false)

  // 错误状态
  const error = ref(null)

  /** 加载套餐列表 */
  async function loadPlans() {
    if (plansLoading.value) return plans.value
    plansLoading.value = true
    error.value = null
    try {
      const cached = localStorage.getItem(PLANS_CACHE_KEY)
      if (cached) {
        const parsed = JSON.parse(cached)
        // 缓存5分钟
        if (Date.now() - parsed.ts < 5 * 60 * 1000) {
          plans.value = parsed.plans
          return plans.value
        }
      }
      const data = await listPlans()
      plans.value = data.plans || []
      localStorage.setItem(PLANS_CACHE_KEY, JSON.stringify({ plans: plans.value, ts: Date.now() }))
      return plans.value
    } catch (e) {
      error.value = e?.message || 'load plans failed'
      return []
    } finally {
      plansLoading.value = false
    }
  }

  /** 加载当前订阅 */
  async function loadSubscription() {
    if (subscriptionLoading.value) return subscription.value
    subscriptionLoading.value = true
    error.value = null
    try {
      const cached = localStorage.getItem(SUBSCRIPTION_CACHE_KEY)
      if (cached) {
        const parsed = JSON.parse(cached)
        if (Date.now() - parsed.ts < 2 * 60 * 1000) {
          subscription.value = parsed.sub
          quotaStatus.value = parsed.quota || quotaStatus.value
          return subscription.value
        }
      }
      const data = await getSubscription()
      subscription.value = data.subscription || null
      quotaStatus.value = data.quota || quotaStatus.value
      localStorage.setItem(SUBSCRIPTION_CACHE_KEY, JSON.stringify({ sub: subscription.value, quota: quotaStatus.value, ts: Date.now() }))
      return subscription.value
    } catch (e) {
      error.value = e?.message || 'load subscription failed'
      return null
    } finally {
      subscriptionLoading.value = false
    }
  }

  /** 订阅套餐 */
  async function subscribe(planCode) {
    error.value = null
    try {
      const result = await subscribePlan(planCode)
      subscription.value = result.subscription
      quotaStatus.value = result.quota || quotaStatus.value
      localStorage.setItem(SUBSCRIPTION_CACHE_KEY, JSON.stringify({ sub: subscription.value, quota: quotaStatus.value, ts: Date.now() }))
      return result
    } catch (e) {
      error.value = e?.message || 'subscribe failed'
      throw e
    }
  }

  /** 取消订阅 */
  async function cancel() {
    error.value = null
    try {
      await cancelSubscription()
      subscription.value = null
      localStorage.removeItem(SUBSCRIPTION_CACHE_KEY)
    } catch (e) {
      error.value = e?.message || 'cancel failed'
      throw e
    }
  }

  /** 升级套餐 */
  async function upgrade(newPlanCode) {
    error.value = null
    try {
      const result = await upgradeSubscription(newPlanCode)
      subscription.value = result.subscription
      quotaStatus.value = result.quota || quotaStatus.value
      localStorage.setItem(SUBSCRIPTION_CACHE_KEY, JSON.stringify({ sub: subscription.value, quota: quotaStatus.value, ts: Date.now() }))
      return result
    } catch (e) {
      error.value = e?.message || 'upgrade failed'
      throw e
    }
  }

  /** 加载账单快照 */
  async function loadBillingSnapshots() {
    if (billingLoading.value) return billingSnapshots.value
    billingLoading.value = true
    try {
      const data = await listBillingSnapshots()
      billingSnapshots.value = data.snapshots || []
      return billingSnapshots.value
    } catch (e) {
      error.value = e?.message || 'load billing failed'
      return []
    } finally {
      billingLoading.value = false
    }
  }

  /** 加载合作伙伴列表 */
  async function loadPartnerships() {
    if (partnershipsLoading.value) return partnerships.value
    partnershipsLoading.value = true
    try {
      const data = await listPartnerships()
      partnerships.value = data.partnerships || []
      return partnerships.value
    } catch (e) {
      error.value = e?.message || 'load partnerships failed'
      return []
    } finally {
      partnershipsLoading.value = false
    }
  }

  /** 检查配额是否充足 */
  function checkQuota(metric) {
    if (!quotaStatus.value || !subscription.value) return true
    const q = quotaStatus.value[metric]
    if (!q) return true
    return q.percentage < 100
  }

  /** 获取配额警告状态 */
  function getQuotaWarning(metric) {
    const q = quotaStatus.value?.[metric]
    if (!q) return 'normal'
    if (q.percentage >= 100) return 'exceeded'
    if (q.percentage >= 80) return 'warning'
    return 'normal'
  }

  return {
    // State
    plans,
    plansLoading,
    subscription,
    subscriptionLoading,
    quotaStatus,
    billingSnapshots,
    partnerships,
    error,

    // Actions
    loadPlans,
    loadSubscription,
    subscribe,
    cancel,
    upgrade,
    loadBillingSnapshots,
    loadPartnerships,

    // Helpers
    checkQuota,
    getQuotaWarning,
  }
})
