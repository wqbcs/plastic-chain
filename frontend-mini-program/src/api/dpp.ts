// R17 C 端数字产品护照（DPP）扫码验证 — 接口编排层。
// 复用后端已建成的 DPP 查询 / 联合验证 / GS1 解析能力，不新增任何后端签署存储。
// 端点对应 backend/internal/handler/batch_passport_handler.go：
//   GetDPP          GET  /api/v1/open/cert/chain/dpp/:batch_no
//   VerifyDPP       GET  /api/v1/open/cert/chain/dpp/:batch_no/verify
//   ResolveGS1DPP   GET  /api/v1/open/cert/chain/dpp/resolve/<gs1-digital-link>
//
// 本模块走 @/utils/request（离线检测 + 指数退避重试），返回值同为信封 { code, message, data }。
// 与 certificate.ts 保持一致，使用具名导入避免历史 `default is not a function` 事故。
import { requestWithRetry } from '@/utils/request'
import type { RequestOptions } from '@/api'

/** 护照视图（backend BatchPassportView，字段按需展示）。 */
export type DPPView = Record<string, unknown>

/** 对外签名条目（ADR-032：Ed25519 over JCS，可离线验证）。 */
export interface DPPSignature {
  algo: string
  kid: string
  signed_at: string
  sig: string
  public_key_url: string
}

/** 联合验证结果（S29 VerifyDPP）。 */
export interface DPPVerifyResult {
  dpp: DPPView
  seal_valid: boolean
  seal_algo: string
  content_valid: boolean
  eidas_valid: boolean
  // 历史记录签发时还没有对外签名 → 空数组，绝不补造
  signatures?: DPPSignature[]
}

/** GS1 Digital Link 解析结果。 */
export interface DPPResolveResult {
  dpp: DPPView
  uri: string
  domain: string
  gtin: string
  batch_no: string
  serial_no: string
  gs1_digital_uri: string
}

type EnvelopeRetryRequest = <T = unknown>(
  options: RequestOptions,
  opts?: unknown
) => Promise<{ code: number; message: string; data: T }>

const requestEnvelope = requestWithRetry as unknown as EnvelopeRetryRequest

// 护照查询 - GET /open/cert/chain/dpp/:batch_no
export async function getDPP(batchNo: string): Promise<DPPView> {
  const env = await requestEnvelope<{ dpp: DPPView }>({
    url: `/open/cert/chain/dpp/${encodeURIComponent(batchNo)}`,
  })
  return env.data.dpp
}

// 联合验证（seal / eidas / content 三态）- GET /open/cert/chain/dpp/:batch_no/verify
export async function verifyDPP(batchNo: string): Promise<DPPVerifyResult> {
  const env = await requestEnvelope<DPPVerifyResult>({
    url: `/open/cert/chain/dpp/${encodeURIComponent(batchNo)}/verify`,
  })
  return env.data
}

// GS1 Digital Link 解析（扫码入口）- GET /open/cert/chain/dpp/resolve/<uri>
// 走通用解析器端点（路径参数，兼容完整 URI 与紧凑 QR 段，batch 优先）。
export async function resolveGS1DPP(uri: string): Promise<DPPResolveResult> {
  const env = await requestEnvelope<DPPResolveResult>({
    url: `/open/cert/chain/dpp/resolve/${encodeURIComponent(uri)}`,
  })
  return env.data
}
