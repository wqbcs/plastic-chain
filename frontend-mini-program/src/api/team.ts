import api from '@/api'

/**
 * R11 团队碳减排排行榜 - C 端接口（复用 @/api 的请求层，自动带 token + 401 刷新）。
 * 所有端点返回服务端信封 { code, message, data }，这里统一解包为 data。
 * 后端契约：backend/internal/handler/team_handler.go + internal/service/team_service.go
 */

/** 排行榜维度：总榜 / 周榜 / 月榜 / 赛季榜。 */
export type TeamScope = 'all' | 'week' | 'month' | 'season'

/** 排序指标：碳减排 / 积分。 */
export type TeamMetric = 'carbon' | 'points'

/** 团队排行榜单条记录（backend service.TeamLeaderboardEntry）。 */
export interface TeamLeaderboardEntry {
  rank: number
  team_id: number
  team_name: string
  avatar_url: string | null
  /** 分层 S/A/B/C/D（按团队总数百分位）。 */
  tier: string
  total_carbon_reduction_kg: number
  total_points: number
  member_count: number
  delta_vs_prev: number
}

/** 团队排行榜响应。 */
export interface TeamLeaderboardResult {
  scope: string
  metric: string
  entries: TeamLeaderboardEntry[]
}

/** 我的团队（backend service.MyTeamResponse）；未入队时后端返回 404。 */
export interface MyTeamResult {
  team_id: number
  /** 该团队的总榜条目；无榜单数据时为 null。 */
  entry: TeamLeaderboardEntry | null
  captain_user_id: number
  role: string
}

/** 团队实体（backend model.Team 的 C 端可见字段）。 */
export interface TeamSummary {
  id: number
  name: string
  type?: string
  invite_code?: string
  captain_user_id?: number
  status?: string
}

/** 加入团队响应。 */
export interface JoinTeamResult {
  team: TeamSummary
  role: string
}

/** 队内成员排名（backend service.TeamMemberEntry）。 */
export interface TeamMemberEntry {
  rank: number
  user_id: number
  nickname: string
  avatar_url: string
  carbon_reduction_kg: number
  is_captain: boolean
  is_current_user: boolean
  improved: boolean
  joined_at?: string
}

/** 团队成员列表（backend service.TeamMemberList）。 */
export interface TeamMemberList {
  team_id: number
  members: TeamMemberEntry[]
}

// ===== F4 团队集体目标（backend service.TeamGoalView + domain/engagement） =====

/** 目标阶梯（阈值单调递增）。 */
export interface TeamGoalTier {
  name: string
  threshold: number
}

/** 团队目标规范（backend engagement.TeamGoalSpec，operator 设定后不可变）。 */
export interface TeamGoalSpec {
  id: string
  title: string
  /** RECYCLED_KG | VERIFIED_RECYCLES | PARTICIPATION_PCT */
  metric: string
  start_at: string
  end_at: string
  tiers: TeamGoalTier[]
}

/** 团队目标进度决策（backend engagement.TeamGoalProgress，JSON 稳定）。 */
export interface TeamGoalProgress {
  goal_id: string
  value: number
  tier_name?: string
  pct: number
  members_contributed: number
  total_members: number
  milestone_unlocked?: string
}

/** 团队目标视图（backend service.TeamGoalView）。 */
export interface TeamGoalView {
  team_id: number
  /** false 表示 operator 尚未配置目标（nil-safe：团队页不硬失败）。 */
  configured: boolean
  goal?: TeamGoalSpec | null
  progress?: TeamGoalProgress | null
}

/**
 * 团队排行榜 - GET /api/v1/leaderboard/team
 * @param scope  all | week | month | season
 * @param metric carbon | points
 * @param limit  返回条数
 * @param force  true 时强制刷新（force=1 使后端缓存失效）
 * 返回 { scope, metric, entries: [ TeamLeaderboardEntry... ] }
 */
export async function getTeamLeaderboard(
  scope: TeamScope = 'all',
  metric: TeamMetric = 'carbon',
  limit: number = 50,
  force: boolean = false
): Promise<TeamLeaderboardResult> {
  const res = await api.request<TeamLeaderboardResult>({
    url: '/leaderboard/team',
    params: { scope, metric, limit, force: force ? 1 : 0 },
  })
  return res.data
}

/**
 * 我的团队 - GET /api/v1/teams/mine
 * 未入队时后端返回 404（data 为空），由调用方自行判断。
 * 返回 { team_id, entry, captain_user_id, role }
 */
export async function getMyTeam(): Promise<MyTeamResult> {
  const res = await api.request<MyTeamResult>({ url: '/teams/mine' })
  return res.data
}

/**
 * 加入团队 - POST /api/v1/teams/join { invite_code }
 * 返回 { team, role }
 */
export async function joinTeam(inviteCode: string): Promise<JoinTeamResult> {
  const res = await api.request<JoinTeamResult>({
    url: '/teams/join',
    method: 'POST',
    data: { invite_code: inviteCode },
  })
  return res.data
}

/**
 * 团队成员（队内个人排名）- GET /api/v1/teams/:id/members
 * 返回 { team_id, members: [ TeamMemberEntry... ] }
 */
export async function getTeamMembers(teamId: number | string): Promise<TeamMemberList> {
  const res = await api.request<TeamMemberList>({ url: `/teams/${teamId}/members` })
  return res.data
}

/**
 * 团队集体目标 - GET /api/v1/teams/:id/goal (F4)
 * 返回 { team_id, configured, goal?, progress? }。
 * configured=false 时 goal/progress 省略（nil-safe），调用方据此渲染"未配置"占位。
 */
export async function getTeamGoal(teamId: number | string): Promise<TeamGoalView> {
  const res = await api.request<TeamGoalView>({ url: `/teams/${teamId}/goal` })
  return res.data
}

export default {
  getTeamLeaderboard,
  getMyTeam,
  joinTeam,
  getTeamMembers,
  getTeamGoal,
}
