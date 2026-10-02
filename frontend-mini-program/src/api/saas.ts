/**
 * SaaS 订阅管理 - API（S54 企业SaaS管理看板）
 * 端点：
 * - GET /api/v1/saas/tenants
 * - GET /api/v1/saas/tenants/:tenant_id
 * - GET /api/v1/saas/tenants/:tenant_id/dashboard
 * - GET /api/v1/saas/tenants/:tenant_id/widgets
 * - GET /api/v1/saas/tenants/:tenant_id/usage
 * - GET /api/v1/saas/tenants/:tenant_id/reports
 */
import api from '@/api'

/** 租户状态。 */
export type TenantStatus = 'active' | 'suspended' | 'expired'

/** 订阅套餐。 */
export type PlanCode = 'free' | 'starter' | 'professional' | 'enterprise'

/** 租户信息。 */
export interface Tenant {
  id: number
  name: string
  org_id: number
  plan_code: PlanCode
  status: TenantStatus
  features: string[]
  created_at: string
  meta?: Record<string, unknown>
}

/** 租户列表响应。 */
export interface TenantListResult {
  tenants: Tenant[]
  total: number
}

/** API密钥。 */
export interface APIKey {
  id: number
  name: string
  key: string
  created_at: string
  expires_at?: string
  is_active: boolean
}

/** 使用配额。 */
export interface UsageQuota {
  tenant_id: number
  api_calls_limit: number
  api_calls_used: number
  passports_limit: number
  passports_used: number
  utilization_rate: number
  quota_status: 'normal' | 'warning' | 'exceeded'
}

/** Dashboard数据。 */
export interface DashboardData {
  tenant_id: number
  stats: TenantStats
  widgets: DashboardWidget[]
  usage_quota: UsageQuota
  recent_activity: ActivityRecord[]
  updated_at: string
}

/** 统计数据。 */
export interface TenantStats {
  total_passports: number
  total_api_calls: number
  total_users: number
  total_recycled_kg: number
}

/** Widget定义。 */
export interface DashboardWidget {
  id: string
  type: 'chart' | 'stat' | 'list'
  title: string
  config: Record<string, unknown>
  position: { x: number; y: number; w: number; h: number }
}

/** 活动记录。 */
export interface ActivityRecord {
  id: number
  type: string
  timestamp: string
  description: string
  metadata?: Record<string, unknown>
}

/** 合规报告。 */
export interface ComplianceReport {
  id: number
  type: string
  period: string
  status: 'draft' | 'published' | 'archived'
  created_at: string
  url?: string
}

/**
 * 获取租户列表 - GET /api/v1/saas/tenants
 */
export async function listTenants(params?: {
  plan_code?: string
  status?: string
  limit?: number
  offset?: number
}): Promise<TenantListResult> {
  const res = await api.request<TenantListResult>({
    url: '/saas/tenants',
    params: params || {},
  })
  return res.data
}

/**
 * 获取租户详情 - GET /api/v1/saas/tenants/:tenant_id
 */
export async function getTenant(tenantID: number): Promise<Tenant> {
  const res = await api.request<Tenant>({ url: `/saas/tenants/${tenantID}` })
  return res.data
}

/**
 * 获取Dashboard数据 - GET /api/v1/saas/tenants/:tenant_id/dashboard
 */
export async function getTenantDashboard(tenantID: number): Promise<DashboardData> {
  const res = await api.request<DashboardData>({ url: `/saas/tenants/${tenantID}/dashboard` })
  return res.data
}

/**
 * 获取Widgets - GET /api/v1/saas/tenants/:tenant_id/widgets
 */
export async function listWidgets(tenantID: number): Promise<DashboardWidget[]> {
  const res = await api.request<{ widgets: DashboardWidget[] }>({ url: `/saas/tenants/${tenantID}/widgets` })
  return res.data.widgets || []
}

/**
 * 获取使用配额 - GET /api/v1/saas/tenants/:tenant_id/usage
 */
export async function getUsageQuota(tenantID: number): Promise<UsageQuota> {
  const res = await api.request<UsageQuota>({ url: `/saas/tenants/${tenantID}/usage` })
  return res.data
}

/**
 * 获取API密钥列表
 */
export async function listAPIKeys(tenantID: number): Promise<APIKey[]> {
  const res = await api.request<{ keys: APIKey[] }>({ url: `/saas/tenants/${tenantID}/api-keys` })
  return res.data.keys || []
}

/**
 * 获取合规报告列表
 */
export async function listComplianceReports(tenantID: number): Promise<ComplianceReport[]> {
  const res = await api.request<{ reports: ComplianceReport[] }>({ url: `/saas/tenants/${tenantID}/reports` })
  return res.data.reports || []
}
