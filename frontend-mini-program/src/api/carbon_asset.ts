/**
 * 企业碳资产 - API（S46 企业碳资产管理）
 * 端点：
 * - GET /api/v1/carbon-assets/account/:org_id
 * - POST /api/v1/carbon-assets/quota/allocate
 * - POST /api/v1/carbon-assets/quota/use
 * - GET /api/v1/carbon-assets/quota/:org_id
 * - GET /api/v1/carbon-assets/credits/:org_id
 * - GET /api/v1/carbon-assets/reports/:org_id
 * - GET /api/v1/carbon-assets/stats/:org_id
 */
import api from '@/api'

/** 配额状态。 */
export type QuotaStatus = 'NORMAL' | 'WARNING' | 'EXCEEDED'

/** 碳配额信息。 */
export interface CarbonQuota {
  org_id: number
  period_start: string
  period_end: string
  allocated_kg: number
  used_kg: number
  remaining_kg: number
  status: QuotaStatus
  usage_percent: number
}

/** 碳信用额度。 */
export interface CarbonCredit {
  id: number
  org_id: number
  source: string
  quantity_kg: number
  certificate_no: string
  status: string
  created_at: string
}

/** 碳报告信息。 */
export interface CarbonReport {
  id: number
  org_id: number
  period: string
  total_emission_kg: number
  total_reduction_kg: number
  net_emission_kg: number
  status: string
  created_at: string
}

/** 统计数据。 */
export interface CarbonStats {
  org_id: number
  total_quota_kg: number
  total_used_kg: number
  total_credits_kg: number
  trend: Array<{ month: string; emission_kg: number; reduction_kg: number }>
}

/**
 * 获取企业碳账户 - GET /api/v1/carbon-assets/account/:org_id
 */
export async function getCarbonAccount(orgID: number): Promise<any> {
  const res = await api.request<any>({ url: `/carbon-assets/account/${orgID}` })
  return res.data
}

/**
 * 分配碳配额 - POST /api/v1/carbon-assets/quota/allocate
 */
export async function allocateQuota(params: {
  org_id: number
  quantity_kg: number
  period_start: string
  period_end: string
  description?: string
}): Promise<{ message: string }> {
  const res = await api.request<{ message: string }>({
    url: '/carbon-assets/quota/allocate',
    method: 'POST',
    data: params,
  })
  return res.data
}

/**
 * 使用碳配额 - POST /api/v1/carbon-assets/quota/use
 */
export async function useQuota(params: {
  org_id: number
  quantity_kg: number
  reference_id?: string
}): Promise<{ message: string }> {
  const res = await api.request<{ message: string }>({
    url: '/carbon-assets/quota/use',
    method: 'POST',
    data: params,
  })
  return res.data
}

/**
 * 获取碳配额列表 - GET /api/v1/carbon-assets/quota/:org_id
 */
export async function getCarbonQuotas(orgID: number): Promise<CarbonQuota[]> {
  const res = await api.request<{ quotas: CarbonQuota[] }>({ url: `/carbon-assets/quota/${orgID}` })
  return res.data.quotas || []
}

/**
 * 获取碳信用列表 - GET /api/v1/carbon-assets/credits/:org_id
 */
export async function getCarbonCredits(orgID: number): Promise<CarbonCredit[]> {
  const res = await api.request<{ credits: CarbonCredit[] }>({ url: `/carbon-assets/credits/${orgID}` })
  return res.data.credits || []
}

/**
 * 获取碳报告列表 - GET /api/v1/carbon-assets/reports/:org_id
 */
export async function getCarbonReports(orgID: number): Promise<CarbonReport[]> {
  const res = await api.request<{ reports: CarbonReport[] }>({ url: `/carbon-assets/reports/${orgID}` })
  return res.data.reports || []
}

/**
 * 获取碳统计数据 - GET /api/v1/carbon-assets/stats/:org_id
 */
export async function getCarbonStats(orgID: number): Promise<CarbonStats> {
  const res = await api.request<CarbonStats>({ url: `/carbon-assets/stats/${orgID}` })
  return res.data
}
