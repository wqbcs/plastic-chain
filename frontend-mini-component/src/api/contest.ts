/**
 * contest.ts - SP-5 赛事配置中心（管理后台）
 * 后端契约：backend/internal/handler/contest_handler.go
 */
import http from '@/api/index'

export interface ContestTemplate {
  id: number
  name: string
  status: string
  start_date?: string
  end_date?: string
  description?: string
}

export interface ContestCreatePayload {
  name: string
  description?: string
  start_date?: string
  end_date?: string
  organization_ids?: number[]
}

export interface ContestUpdatePayload extends Partial<ContestCreatePayload> {}

// 赛事模板列表（服务端分页 + 搜索/状态/排序）
export async function listContests(
  page = 1,
  pageSize = 20,
  opts: { keyword?: string; status?: string; orderBy?: string; orderDir?: string } = {},
): Promise<unknown> {
  const params: Record<string, unknown> = { page, page_size: pageSize }
  if (opts.keyword) params.keyword = opts.keyword
  if (opts.status) params.status = opts.status
  if (opts.orderBy) params.order_by = opts.orderBy
  if (opts.orderDir) params.order_dir = opts.orderDir
  return http.get('/admin/contest-templates', { params })
}

// 新建赛事模板
export async function createContest(payload: ContestCreatePayload): Promise<ContestTemplate> {
  return http.post('/admin/contest-templates', payload)
}

// 编辑赛事模板（含组织绑定 organization_ids）
export async function updateContest(id: number, payload: ContestUpdatePayload): Promise<ContestTemplate> {
  return http.put(`/admin/contest-templates/${id}`, payload)
}

// 删除赛事模板（status -> REMOVED）
export async function deleteContest(id: number): Promise<void> {
  return http.delete(`/admin/contest-templates/${id}`)
}

// 绑定参赛组织（全量替换）
export async function bindContestOrgs(id: number, organizationIds: number[]): Promise<void> {
  return http.post(`/admin/contest-templates/${id}/organizations`, {
    organization_ids: organizationIds,
  })
}

// 生成大屏快照
export async function generateBigScreen(id: number): Promise<void> {
  return http.post(`/admin/contest-templates/${id}/generate-bigscreen`)
}

// 克隆模板
export async function cloneContest(id: number): Promise<ContestTemplate> {
  return http.post(`/admin/contest-templates/${id}/clone`)
}
