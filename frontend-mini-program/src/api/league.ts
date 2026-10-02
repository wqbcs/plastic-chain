import api from '@/api'

/**
 * SP-3 跨校联赛 - 接口（复用 @/api 请求层）。
 * 端点对应 backend/internal/handler/league_handler.go、contest_handler.go、
 * organization_handler.go；均返回信封 { code, message, data }，这里解包为 data。
 */

/** 联赛榜单条记录（backend service.LeagueEntry）。 */
export interface LeagueEntry {
  rank: number
  organization_id: number
  organization_name: string
  /** 分层 S/A/B/C/D（按组织总数百分位）。 */
  tier: string
  score: number
  member_count: number
  team_count: number
}

/** 联赛榜响应（backend service.LeagueResult）。 */
export interface LeagueResult {
  scope: string
  metric: string
  /** 仅在按组织钻取时返回。 */
  organization_id?: number
  entries: LeagueEntry[]
}

/** 赛事模板（backend model.ContestTemplate）。 */
export interface ContestTemplate {
  id: number
  name: string
  /** CAMPUS_CARBON / CLASS_DORM / ENTERPRISE_ESG / GOV_CARBON。 */
  scene: string
  /** points / carbon。 */
  metric: string
  season_start: string
  season_end: string
  reward_points: number
  /** POINTS / PRODUCT。 */
  reward_type: string
  certificate_ref: string
  /** DRAFT / ACTIVE。 */
  status: string
  created_at: string
  updated_at: string
}

/** 赛事模板列表响应。 */
export interface ContestTemplateList {
  templates: ContestTemplate[]
}

/** 组织（backend model.Organization 的常用字段）。 */
export interface Organization {
  id: number
  name: string
  /** SCHOOL / ORG / ENTERPRISE / COMMUNITY / GOVERNMENT / PROCESSING_SHOP。 */
  type: string
  /** ACTIVE / INACTIVE。 */
  status: string
  /** R12 CO-3：是否为已认证生产者。 */
  certified?: boolean
  cert_type?: string
  cert_no?: string
  cert_issued_at?: string | null
  cert_expires_at?: string | null
  cert_logo_url?: string
  factory_tour_url?: string
}

/** 组织列表响应。 */
export interface OrganizationList {
  organizations: Organization[]
}

/**
 * 联赛榜 - GET /api/v1/leaderboard/league
 * @param orgID  组织 id；null = 组织级总榜，给定 = 该组织内团队钻取
 * @param scope  all | week | month | season
 * @param metric carbon | points
 * @param limit  返回条数
 * 返回 LeagueResult：{ scope, metric, organization_id?, entries: [ LeagueEntry... ] }
 */
export async function getLeague(
  orgID: number | null = null,
  scope: string = 'all',
  metric: string = 'carbon',
  limit: number = 50
): Promise<LeagueResult> {
  const params: Record<string, string | number> = { scope, metric, limit }
  if (orgID != null) params.organization_id = orgID
  const res = await api.request<LeagueResult>({ url: '/leaderboard/league', params })
  return res.data
}

/**
 * 活跃赛事模板 - GET /api/v1/contest-templates
 * 返回 { templates: [ ContestTemplate... ] }
 */
export async function getContestTemplates(): Promise<ContestTemplateList> {
  const res = await api.request<ContestTemplateList>({ url: '/contest-templates' })
  return res.data
}

/**
 * 活跃组织 - GET /api/v1/organizations
 * 返回 { organizations: [ Organization... ] }
 */
export async function getOrganizations(): Promise<OrganizationList> {
  const res = await api.request<OrganizationList>({ url: '/organizations' })
  return res.data
}
