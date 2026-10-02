/**
 * processingShop.ts - R12 第三波 FE-2 加工坊协作端（管理后台）
 * 后端契约：backend/internal/handler/processing_shop_handler.go
 */
import http from '@/api/index'

/** 加工坊选项（下拉列表） */
export interface ProcessingShop {
  id: number
  name: string
  status: string
}

/** 批次状态枚举 */
export type BatchStatus = 'PENDING' | 'IN_PROGRESS' | 'COMPLETED' | 'CANCELLED'

/** 加工批次 */
export interface ProcessingBatch {
  id: number
  shop_id: number
  shop_name?: string
  status: BatchStatus
  material_type?: string
  weight_kg?: number
  created_at?: string
  updated_at?: string
  remark?: string
}

/** 批次创建/分配载荷 */
export interface CreateBatchPayload {
  shop_id: number
  material_type?: string
  weight_kg?: number
  remark?: string
}

/** 批次状态流转载荷 */
export interface AdvanceBatchPayload {
  to_status: BatchStatus
  remark?: string
}

/** 成品录入载荷 */
export interface RecordProductPayload {
  product_type: string
  weight_kg: number
  remark?: string
}

// 加工坊组织下拉 - GET /api/v1/admin/processing-shops
export async function listProcessingShops(): Promise<ProcessingShop[]> {
  return http.get('/admin/processing-shops')
}

// 分配 / 新建批次 - POST /api/v1/admin/processing-batches
export async function createProcessingBatch(payload: CreateBatchPayload): Promise<ProcessingBatch> {
  return http.post('/admin/processing-batches', payload)
}

// 批次列表（服务端分页 + 状态/关键字过滤）- GET /api/v1/admin/processing-batches
export async function listProcessingBatches(
  page = 1,
  pageSize = 20,
  opts: { status?: BatchStatus; keyword?: string } = {},
): Promise<{ items: ProcessingBatch[]; pagination: { page: number; page_size: number; total: number; total_pages: number } }> {
  const params: Record<string, unknown> = { page, page_size: pageSize }
  if (opts.status) params.status = opts.status
  if (opts.keyword) params.keyword = opts.keyword
  return http.get('/admin/processing-batches', { params })
}

// 批次详情 - GET /api/v1/admin/processing-batches/:id
export async function getProcessingBatch(id: number): Promise<ProcessingBatch> {
  return http.get(`/admin/processing-batches/${id}`)
}

// 状态流转 - POST /api/v1/admin/processing-batches/:id/advance
export async function advanceBatch(id: number, toStatus: BatchStatus, remark = ''): Promise<ProcessingBatch> {
  return http.post(`/admin/processing-batches/${id}/advance`, { to_status: toStatus, remark })
}

// 成品录入 - POST /api/v1/admin/processing-batches/:id/product
export async function recordProduct(id: number, payload: RecordProductPayload): Promise<ProcessingBatch> {
  return http.post(`/admin/processing-batches/${id}/product`, payload)
}
