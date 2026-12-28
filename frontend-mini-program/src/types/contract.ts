/**
 * 塑链 C 端 · 全局契约类型（单一事实来源，对应架构文档附录 A）。
 *
 * 契约要点（防止回归）：
 * - request(): Promise<Envelope<T>> —— C 端请求返回「信封」，业务函数再解包出 T。
 * - 不要对返回的 T 再取 .data（信封已在 api 层解包）；
 *   orderResponse.dispatch.candidates 即 RecoveryCandidate[]（不是 .data.dispatch）。
 * - ApiError 与后台 envelope.ts 的 ApiError 同构，便于跨端错误透传。
 */

/** 后端统一响应信封。 */
export interface Envelope<T = unknown> {
  code: number
  message?: string
  data: T
}

/** 统一 API 错误（与后台 ApiError 同构；C 端透传 code / message）。 */
export class ApiError extends Error {
  code: number
  data: unknown
  constructor(code: number, message?: string, data?: unknown) {
    super(message || '请求失败')
    this.name = 'ApiError'
    this.code = code
    this.data = data
  }
}

/** 回收候选点（与 backend DispatchService.Recommend 候选结构一致）。 */
export interface RecoveryCandidate {
  point_id: string | number
  name: string
  distance_m: number
  remaining_kg: number
  lat: number
  lng: number
  /**
   * 该点位当前配齐了可登录的核验员（后端 HasVerifier 派生）。
   * 派单排序把这一位放在距离之前：宁可多走几百米，也要能当场核销拿到积分。
   * 旧后端不返回该字段时为 undefined —— 界面按「未知」处理，不当作没人核销。
   */
  verifier_ready?: boolean
}

/** 派单方案：回收候选点列表。 */
export interface DispatchPlan {
  candidates: RecoveryCandidate[]
}

/** 提交回收订单的返回（内层 data）。 */
export interface SubmitRecyclingOrderResult {
  dispatch: DispatchPlan
}
