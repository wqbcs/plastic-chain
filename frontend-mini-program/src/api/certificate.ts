// 注意：@/utils/request 的默认导出是 { requestWithRetry, getOfflineState } 对象，
// 不是函数本身。历史上本模块误用默认导入并直接调用，运行期必抛
// `TypeError: default is not a function`（与 notification/verifier 误用 api.get 同类事故）。
// 这里改用具名导入，与 request.test.js / OP-2 其它调用方保持一致。
import { requestWithRetry } from '@/utils/request'
import type { Envelope } from '@/types/contract'
import type { RequestOptions } from '@/api'

/**
 * FE-5 链上存证 / 碳普惠（C 端）。端点对应 backend/internal/handler/cert_handler.go
 *
 * 本模块走 @/utils/request（离线检测 + 指数退避重试），它在内部复用 @/api 的
 * token 注入与 401 单飞刷新；返回值同样是信封 { code, message, data }。
 */

/** 证书主体类型。 */
export type CertSubjectType = 'USER' | 'TEAM'

/** 证书记录（backend model.CertRecord）。 */
export interface CertRecord {
  id: number
  /** CERT-{YYYYMMDD}-{rand6}。 */
  cert_no: string
  subject_type: CertSubjectType
  subject_id: number
  subject_name: string
  carbon_kg: number
  /** 关联存证引用（摘要）。 */
  source_ref: string
  /** sha256 防篡改摘要。 */
  payload_hash: string
  verify_url: string
  issued_by: number
  issued_at: string
  created_at: string
  updated_at: string
}

/** 我的证书列表响应。 */
export interface MyCertificatesResult {
  certificates: CertRecord[]
}

/** 签发证书入参（backend service.IssueCertReq）。 */
export interface IssueCertificatePayload {
  subject_type: CertSubjectType
  subject_id?: number
}

/** requestWithRetry 的重试/回调选项（见 @/utils/request）。 */
export interface RetryOptions {
  retries?: number
  retryDelay?: number
  onOffline?: () => void
  onError?: (err: unknown) => void
}

/**
 * @/utils/request 目前仍是 JS 模块，其推断签名丢失了内层业务数据的泛型。
 * 这里收窄为「与 @/api.request 同构的信封语义」，让本模块的解包在编译期可验证。
 * （后续 @/utils/request 迁移到 TS 后可移除此适配。）
 */
type EnvelopeRetryRequest = <T = unknown>(
  options: RequestOptions,
  opts?: RetryOptions
) => Promise<Envelope<T>>

const requestEnvelope = requestWithRetry as unknown as EnvelopeRetryRequest

// 我的证书列表 - GET /api/v1/certificates/me
export async function getMyCertificates(): Promise<MyCertificatesResult> {
  const env = await requestEnvelope<MyCertificatesResult>({ url: '/certificates/me' })
  return env.data
}

// 签发证书 - POST /api/v1/certificates/issue
// payload: { subject_type: 'USER' | 'TEAM', subject_id?: number }
export async function issueCertificate(payload: IssueCertificatePayload): Promise<CertRecord> {
  const env = await requestEnvelope<CertRecord>({
    url: '/certificates/issue',
    method: 'POST',
    data: payload,
  })
  return env.data
}

// 查看 / 验证证书 - GET /api/v1/certificates/:cert_no
export async function getCertificate(certNo: string): Promise<CertRecord> {
  const env = await requestEnvelope<CertRecord>({ url: `/certificates/${certNo}` })
  return env.data
}
