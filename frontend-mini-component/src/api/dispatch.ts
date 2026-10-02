/**
 * dispatch.ts - R12 FE-4 智能派单 / 分布式微循环调度（管理后台）
 * 后端契约：backend/internal/handler/dispatch_handler.go
 */
import http from '@/api/index'

/** 派单状态枚举 */
export type DispatchTaskStatus = 'PENDING' | 'ASSIGNED' | 'IN_TRANSIT' | 'COMPLETED' | 'CANCELLED' | 'MANUAL_OVERRIDE'

/** 派单记录 */
export interface DispatchTask {
  id: number
  status: DispatchTaskStatus
  point_id: number
  point_name?: string
  weight_kg?: number
  assigned_at?: string
  completed_at?: string
  note?: string
}

/** 调度看板聚合数据 */
export interface DispatchBoard {
  date: string
  points: Array<{
    point_id: number
    point_name: string
    load_rate: number
    assigned_today: number
    pending_verify: number
  }>
  total_assigned: number
  total_pending: number
}

/** 碳减排汇总 */
export interface CarbonSummary {
  total_carbon_kg: number
  daily: Array<{ date: string; carbon_kg: number }>
  from?: string
  to?: string
}

/** 团队证书数据 */
export interface TeamCert {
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
): Promise<DispatchTask> {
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
