/**
 * team.ts - R11 团队管理（后台）
 * 全部走 /admin/teams*，复用 admin 鉴权拦截器。
 * 后端契约：backend/internal/handler/team_handler.go
 */
import http from '@/api/index'

/** 团队类型枚举 */
export type TeamType = 'community' | 'enterprise' | 'school' | 'other'

/** 团队状态枚举 */
export type TeamStatus = 'ACTIVE' | 'INACTIVE'

/** 团队实体 */
export interface Team {
  id: number
  name: string
  type?: TeamType
  invite_code?: string
  captain_user_id?: number
  status?: TeamStatus
  member_count?: number
  created_at?: string
  updated_at?: string
}

/** 团队成员记录 */
export interface TeamMember {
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

/** 团队成员列表响应 */
export interface TeamMemberList {
  team_id: number
  members: TeamMember[]
}

/** 团队列表查询参数 */
export interface TeamListOpts {
  keyword?: string
  type?: TeamType
  status?: TeamStatus
  orderBy?: string
  orderDir?: string
}

/** 团队创建载荷 */
export interface CreateTeamPayload {
  name: string
  type?: TeamType
  captain_user_id?: number
}

/** 团队更新载荷（部分更新） */
export interface UpdateTeamPayload {
  name?: string
  type?: TeamType
  status?: TeamStatus
}

// 团队列表（服务端分页 + 搜索/类型/状态/排序），返回 { total, teams }
// opts: { keyword, type, status, orderBy, orderDir }
export async function listTeams(
  page = 1,
  pageSize = 20,
  opts: TeamListOpts = {},
): Promise<{ items: Team[]; pagination: { page: number; page_size: number; total: number; total_pages: number } }> {
  const params: Record<string, unknown> = { page, page_size: pageSize }
  if (opts.keyword) params.keyword = opts.keyword
  if (opts.type) params.type = opts.type
  if (opts.status) params.status = opts.status
  if (opts.orderBy) params.order_by = opts.orderBy
  if (opts.orderDir) params.order_dir = opts.orderDir
  return http.get('/admin/teams', { params })
}

// 新建团队（可选指定队长），返回 { team }
export async function createTeam(payload: CreateTeamPayload): Promise<{ team: Team }> {
  return http.post('/admin/teams', payload)
}

// 编辑团队（部分更新），返回 { team }
export async function updateTeam(id: number, payload: UpdateTeamPayload): Promise<{ team: Team }> {
  return http.put(`/admin/teams/${id}`, payload)
}

// 停用团队（status -> INACTIVE），返回 { ok: true }
export async function deactivateTeam(id: number): Promise<{ ok: boolean }> {
  return http.post(`/admin/teams/${id}/deactivate`)
}

// 团队成员（队内个人排名 + 队长标记），返回 { team_id, members }
export async function getTeamMembers(id: number): Promise<TeamMemberList> {
  return http.get(`/admin/teams/${id}/members`)
}
