/**
 * appeal.ts - FE-10 争议申诉工单 C 端接口
 *
 * 后端契约：backend/internal/handler/appeal_handler.go
 *   POST /appeals        -> 成功: Appeal 行
 *   GET  /appeals        -> { items: Appeal[], pagination: { total } }
 *   GET  /appeals/:id    -> Appeal 行
 *
 * 统一请求层见 @/api（自动带 token + 401 单飞刷新重放）。
 */
import api from '@/api'

/** 申诉工单状态。 */
export type AppealStatus = 'OPEN' | 'RESOLVED' | 'CLOSED'

/** 申诉工单（backend model.Appeal）。 */
export interface Appeal {
  id: number
  order_id: number
  user_id: number
  reason_code: string
  description: string
  image_urls: string
  status: AppealStatus
  handler_id: number
  resolution: string
  due_at: string | null
  resolved_at: string | null
  created_at: string
}

/** 提交申诉入参。 */
export interface AppealPayload {
  order_id: number
  reason_code: string
  description?: string
  image_urls?: string
}

export interface AppealListResult {
  items: Appeal[]
  pagination: { total: number; page: number; page_size: number }
}

/** 提交申诉。 */
export async function submitAppeal(payload: AppealPayload): Promise<Appeal> {
  const res = await api.request<Appeal>({
    url: '/appeals',
    method: 'POST',
    data: payload,
  })
  return res.data
}

/** 拉取本人申诉工单。 */
export async function listAppeals(params: { page?: number; page_size?: number } = {}): Promise<AppealListResult> {
  const res = await api.request<AppealListResult>({ url: '/appeals', params })
  return res.data
}

/** 查看本人单条申诉。 */
export async function getAppeal(id: number | string): Promise<Appeal> {
  const res = await api.request<Appeal>({ url: `/appeals/${id}` })
  return res.data
}

export default { submitAppeal, listAppeals, getAppeal }
