/**
 * passport.ts - 批次护照（DPP）运营侧 API
 *
 * 后端契约（backend/internal/app/app.go）：
 *   GET /admin/batch-passports?org_id=   → 某组织下的护照列表（BatchPassportView）
 *   GET /admin/batch-passports/:batch_no → 单本护照
 *   GET /open/cert/chain/dpp/:batch_no/verify → 六层联合校验（公开端点，无需登录，
 *        管理后台直接调它，是为了让运营看到的结论和消费者扫码看到的**同一套**
 *        判定，而不是后台自己再算一遍）
 */
import http from '@/api/index'

/** 护照列表项：与 service.BatchPassportView 对齐（只列运营要看的字段） */
export interface PassportSummary {
  batch_no: string
  product_name: string
  product_name_display?: string
  material_type: string
  material_type_display?: string
  product_id?: string
  registry_id?: string
  input_kg: number
  output_kg: number
  recycled_content_pct: number
  carbon_footprint_kg: number
  certified?: boolean | null
  cert_no?: string
  cert_type?: string
  /** 证书印章哈希；仅 DONE / SHIPPED 才下发（未完成批次为空是刻意的） */
  seal_hash?: string
  algo?: string
  /** eIDAS 高级电子印章哈希；只有真的盖过才有值 */
  eidas_seal_hash?: string
  status: string
  status_display?: string
  created_at: string
  updated_at: string
}

/** 单条合规规则失败项（后端 ConformanceRuleError：id / layer / message）。 */
export interface ConformanceRuleError {
  id?: string
  layer?: string
  /** 后端英文诊断文案；后台按 house 规则不直显，规则文案本地化见 backlog。 */
  message?: string
}

/** 联合校验响应：字段名与 DPP 公开端点 VerifyDPP 扁平契约一致，前端只做展示映射。 */
export interface PassportVerifyResult {
  valid?: boolean
  seal_valid?: boolean
  seal_algo?: string
  eidas_valid?: boolean
  eidas_status?: string
  content_valid?: boolean
  conformance_status?: string
  conformance_errors?: ConformanceRuleError[]
  signature?: { state?: string; kid?: string; signed_at?: string }
  dpp?: unknown
  [key: string]: unknown
}

/** 列出某组织名下的批次护照 */
export async function listPassportsByOrg(orgId: number): Promise<PassportSummary[]> {
  const res = await http.get('/admin/batch-passports', { params: { org_id: orgId } })
  return (res as { passports?: PassportSummary[] }).passports || []
}

/** 单本护照详情 */
export async function getPassport(batchNo: string): Promise<PassportSummary | null> {
  const res = await http.get(`/admin/batch-passports/${encodeURIComponent(batchNo)}`)
  return (res as { dpp?: PassportSummary }).dpp || null
}

/** 六层联合校验：与消费者扫码拿到的结论同源 */
export async function verifyPassport(batchNo: string): Promise<PassportVerifyResult> {
  return http.get(`/open/cert/chain/dpp/${encodeURIComponent(batchNo)}/verify`)
}
