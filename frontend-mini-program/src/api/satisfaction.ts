/**
 * satisfaction.ts - UX-4 NPS·CSI 满意度调研 C 端接口
 *
 * 后端契约：backend/internal/handler/satisfaction_handler.go
 *   GET  /satisfaction/can-submit   -> { can_submit: boolean }（30 天节流）
 *   POST /satisfaction/submit       -> 成功: SatisfactionSurvey 行
 *                                     节流: { ok:false, throttled:true, message }
 *
 * 统一请求层见 @/api（自动带 token + 401 单飞刷新重放）。
 * 注意：本模块使用 api.request（默认导出中确有的底层方法），不依赖已废弃的 api.get 封装。
 */
import api from '@/api'

/** 是否可提交调研（服务端 30 天节流）。 */
export interface CanSubmitResult {
  can_submit: boolean
}

/** 提交调研的入参。 */
export interface SatisfactionPayload {
  /** 调研场景，默认 global。 */
  scope?: string
  /** 0-10 推荐意愿（与 csat_score 至少填一项）。 */
  nps_score?: number | null
  /** 1-5 满意度。 */
  csat_score?: number | null
  /** 可选文字反馈（≤512）。 */
  comment?: string
}

/** 提交成功时返回的调研行（backend model.SatisfactionSurvey）。 */
export interface SatisfactionSurvey {
  id: number
  user_id: number
  scope: string
  nps_score: number | null
  csat_score: number | null
  comment: string
  created_at: string
}

/** 命中 30 天节流时的返回。 */
export interface SatisfactionThrottled {
  ok: false
  throttled: true
  message: string
}

/** 提交调研的返回：成功行或节流提示。 */
export type SubmitSatisfactionResult = SatisfactionSurvey | SatisfactionThrottled

/**
 * 查询当前用户此刻是否可提交调研（服务端 30 天节流）。
 */
export async function canSubmit(): Promise<CanSubmitResult> {
  const res = await api.request<CanSubmitResult>({ url: '/satisfaction/can-submit' })
  return res.data
}

/**
 * 提交 NPS / CSAT 调研。
 * 成功返回 SatisfactionSurvey 行；节流返回 { ok:false, throttled:true, message }。
 */
export async function submitSatisfaction(
  payload: SatisfactionPayload
): Promise<SubmitSatisfactionResult> {
  const res = await api.request<SubmitSatisfactionResult>({
    url: '/satisfaction/submit',
    method: 'POST',
    data: payload,
  })
  return res.data
}

export default { canSubmit, submitSatisfaction }
