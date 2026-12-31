/**
 * dispatch.ts - R12 FE-4 智能派单 / 分布式微循环调度（管理后台）
 * 后端契约：backend/internal/handler/dispatch_handler.go
 */
import http from '@/api/index'

/** 派单状态枚举（与后端 model.DispatchStatus* 对齐：RECOMMENDED / ASSIGNED / MANUAL_OVERRIDE） */
export type DispatchTaskStatus = 'RECOMMENDED' | 'ASSIGNED' | 'MANUAL_OVERRIDE'

/** 派单记录（字段对齐后端 model.DispatchTask JSON） */
export interface DispatchTask {
  id: number
  source_type: string
  source_order_id: number
  user_id: number
  origin_lat: number
  origin_lng: number
  assigned_point_id: number
  assigned_distance_m: number
  candidate_json?: string
  saved_carbon_kg: number
  status: DispatchTaskStatus
  operator_id?: number
  note?: string
  created_at?: string
  updated_at?: string
}

/** 看板单点位负载聚合（对齐后端 service.DispatchBoardLoad JSON） */
export interface DispatchBoardPointLoad {
  point_id: number
  name: string
  load_pct: number
  today_assigned: number
  pending_verify: number
}

/** 调度看板响应信封（GET /admin/dispatch/board → data.boards） */
export interface DispatchBoard {
  boards: DispatchBoardPointLoad[]
}

/** 全平台隐性碳减排汇总（GET /admin/dispatch/carbon-summary） */
export interface CarbonSummary {
  saved_carbon_kg: number
  from?: string
  to?: string
  subject_type?: string
  subject_id?: number
}

/** 团队碳证记录（POST /admin/dispatch/certificates/team → data 为 CertRecord 公开子集） */
export interface TeamCert {
  id: number
  cert_no: string
  subject_type: string
  subject_id: number
  carbon_kg: number
  issued_at: string
}

// 调度看板（按回收点聚合负载率/今日指派/待核验，只读）—— GET /admin/dispatch/board?date=
export async function getDispatchBoard(date = ''): Promise<DispatchBoard> {
  return http.get('/admin/dispatch/board', { params: date ? { date } : {} })
}

// 派单列表（服务端分页 + 状态过滤）—— GET /admin/dispatch/tasks?page=&page_size=&status=
export async function listDispatchTasks(
  page = 1,
  pageSize = 20,
  status = '',
): Promise<{ items: DispatchTask[]; pagination: { page: number; page_size: number; total: number; total_pages: number } }> {
  const params: Record<string, unknown> = { page, page_size: pageSize }
  if (status) params.status = status
  return http.get('/admin/dispatch/tasks', { params })
}

// 手动改派（MANUAL_OVERRIDE）—— POST /admin/dispatch/tasks/:id/reassign { new_point_id, note }
export async function reassignDispatchTask(
  id: number,
  newPointID: number,
  note = '',
): Promise<{ task: DispatchTask; new_point_id: number }> {
  return http.post(`/admin/dispatch/tasks/${id}/reassign`, { new_point_id: newPointID, note })
}

// 全平台隐性碳减排汇总 —— GET /admin/dispatch/carbon-summary?from=&to=
export async function getCarbonSummary(from = '', to = ''): Promise<CarbonSummary> {
  const params: Record<string, string> = {}
  if (from) params.from = from
  if (to) params.to = to
  return http.get('/admin/dispatch/carbon-summary', { params })
}

// 出全平台按日汇总 TEAM 证书（R9）—— POST /admin/dispatch/certificates/team { carbon_kg? }
export async function issueTeamCert(carbonKg: number | null = null): Promise<TeamCert> {
  return http.post('/admin/dispatch/certificates/team', carbonKg == null ? {} : { carbon_kg: carbonKg })
}
