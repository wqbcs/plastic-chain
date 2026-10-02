import api from '@/api'

/**
 * satisfaction.js - UX-4 NPS·CSI 满意度调研 管理后台接口
 *
 * 后端契约：backend/internal/handler/satisfaction_handler.go
 *   GET /admin/satisfaction/aggregate?scope=global
 *
 * 注意：响应拦截器已在 @/api 内解包信封（unwrap），api.get 实际返回的是
 * 信封内的 data（SatisfactionAggregate），而非 AxiosResponse。此处显式标注返回类型，
 * 避免调用方误用 res.data（历史视图的潜在运行时缺陷）。
 */
export interface SatisfactionAggregate {
  scope: string
  count: number
  nps: number
  csat: number
  csi: number
  promoters: number
  passives: number
  detractors: number
}

export async function getSatisfactionAggregate(scope = 'global'): Promise<SatisfactionAggregate> {
  const res = await api.get('/admin/satisfaction/aggregate', { params: { scope } })
  // 拦截器已解包，运行期 res 即 SatisfactionAggregate；此处跨 AxiosResponse 类型断言。
  return res as unknown as SatisfactionAggregate
}

export default { getSatisfactionAggregate }
