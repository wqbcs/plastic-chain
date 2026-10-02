/**
 * SaaS 商业化 API（S75 后端已实现）
 *
 * 端点（后端）：
 * - GET    /api/v1/saas/plans
 * - GET    /api/v1/saas/plans/:id
 * - POST   /api/v1/saas/plans
 * - PUT    /api/v1/saas/plans/:id
 * - DELETE /api/v1/saas/plans/:id/archive
 * - GET    /api/v1/saas/subscription
 * - POST   /api/v1/saas/subscription/subscribe
 * - POST   /api/v1/saas/subscription/cancel
 * - POST   /api/v1/saas/subscription/upgrade
 * - POST   /api/v1/saas/billing/snapshot
 * - GET    /api/v1/saas/billing/snapshots
 * - GET    /api/v1/saas/partnerships
 * - POST   /api/v1/saas/partnerships
 * - PUT    /api/v1/saas/partnerships/:id
 * - POST   /api/v1/saas/partnerships/:id/referral
 */

import api from '@/api'

/** 套餐列表 */
export async function listPlans() {
  const res = await api.request({ url: '/saas/plans' })
  return res.data
}

/** 获取套餐详情 */
export async function getPlan(planId) {
  const res = await api.request({ url: `/saas/plans/${planId}` })
  return res.data
}

/** 创建套餐 */
export async function createPlan(data) {
  const res = await api.request({
    url: '/saas/plans',
    method: 'POST',
    data,
  })
  return res.data
}

/** 更新套餐 */
export async function updatePlan(planId, data) {
  const res = await api.request({
    url: `/saas/plans/${planId}`,
    method: 'PUT',
    data,
  })
  return res.data
}

/** 归档套餐 */
export async function archivePlan(planId) {
  const res = await api.request({
    url: `/saas/plans/${planId}/archive`,
    method: 'DELETE',
  })
  return res.data
}

/** 获取当前订阅 */
export async function getSubscription() {
  const res = await api.request({ url: '/saas/subscription' })
  return res.data
}

/** 订阅套餐 */
export async function subscribePlan(planCode) {
  const res = await api.request({
    url: '/saas/subscription/subscribe',
    method: 'POST',
    data: { plan_code: planCode },
  })
  return res.data
}

/** 取消订阅 */
export async function cancelSubscription() {
  const res = await api.request({
    url: '/saas/subscription/cancel',
    method: 'POST',
  })
  return res.data
}

/** 升级套餐 */
export async function upgradeSubscription(newPlanCode) {
  const res = await api.request({
    url: '/saas/subscription/upgrade',
    method: 'POST',
    data: { new_plan_code: newPlanCode },
  })
  return res.data
}

/** 计量API调用 */
export async function meterAPICall(idempotencyKey) {
  const res = await api.request({
    url: '/saas/subscription/meter/api',
    method: 'POST',
    data: { idempotency_key: idempotencyKey },
  })
  return res.data
}

/** 计量护照生成 */
export async function meterPassport(idempotencyKey) {
  const res = await api.request({
    url: '/saas/subscription/meter/passport',
    method: 'POST',
    data: { idempotency_key: idempotencyKey },
  })
  return res.data
}

/** 生成账单快照 */
export async function generateBillingSnapshot() {
  const res = await api.request({
    url: '/saas/billing/snapshot',
    method: 'POST',
  })
  return res.data
}

/** 获取账单快照列表 */
export async function listBillingSnapshots() {
  const res = await api.request({ url: '/saas/billing/snapshots' })
  return res.data
}

/** 获取合作伙伴列表 */
export async function listPartnerships() {
  const res = await api.request({ url: '/saas/partnerships' })
  return res.data
}

/** 创建合作伙伴 */
export async function createPartnership(data) {
  const res = await api.request({
    url: '/saas/partnerships',
    method: 'POST',
    data,
  })
  return res.data
}

/** 更新合作伙伴 */
export async function updatePartnership(id, data) {
  const res = await api.request({
    url: `/saas/partnerships/${id}`,
    method: 'PUT',
    data,
  })
  return res.data
}

/** 记录推荐 */
export async function recordReferral(partnershipId, customerId) {
  const res = await api.request({
    url: `/saas/partnerships/${partnershipId}/referrals`,
    method: 'POST',
    data: { customer_id: customerId },
  })
  return res.data
}
