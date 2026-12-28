// CO-5 碳核算口径 — C 端「碳减排怎么算的」页的数据源。
//
// 端点：GET /api/v1/open/carbon/methodology（免密钥消费者组，IP 限流 20/min）。
// 与第三方集成用的 GET /api/v1/carbon/methodology 返回同一份披露数据，
// 差别只在鉴权：消费者手机上不可能有 X-Api-Key，把口径锁在密钥后等于不披露。
//
// 为什么单独一层：页面要展示的是「因子 + 来源 + 标准版本 + 边界 + 不确定度」，
// 这些字段由后端 CarbonCoefficient 承载，前端不复制任何数字，避免两处漂移。
import { requestWithRetry } from '@/utils/request'
import type { RequestOptions } from '@/api'

/** 单个材质的核算因子与溯源信息（backend model.CarbonCoefficient 子集）。 */
export interface CarbonCoefficient {
  id?: number
  material_type: string
  recycle_reduction_factor: number
  transport_emission_factor?: number
  processing_energy_factor?: number
  grid_electricity_emission?: number
  factor_unit?: string
  source?: string
  source_name?: string
  standard_version?: string
  source_url?: string
  boundary?: string
  uncertainty_note?: string
  effective_from?: string
  effective_to?: string | null
}

export interface CarbonMethodology {
  methodology: string
  disclaimer: string
  coefficients: CarbonCoefficient[]
}

type EnvelopeRetryRequest = <T = unknown>(
  options: RequestOptions,
  opts?: unknown
) => Promise<{ code: number; message: string; data: T }>

const requestEnvelope = requestWithRetry as unknown as EnvelopeRetryRequest

/** 碳核算口径（方法名 + 免责声明 + 各材质因子与溯源）。 */
export async function getCarbonMethodology(): Promise<CarbonMethodology> {
  const env = await requestEnvelope<CarbonMethodology>({
    url: '/open/carbon/methodology',
  })
  const data = env.data || ({} as CarbonMethodology)
  return {
    methodology: data.methodology || '',
    disclaimer: data.disclaimer || '',
    // 只保留真正参与核算的因子：后端已按 is_active 过滤，这里再挡一次 0/负数，
    // 避免运营录错把「0 kgCO₂e/kg」当成一个真实来源展示出去。
    coefficients: (data.coefficients || []).filter(
      (c) => c && Number(c.recycle_reduction_factor) > 0
    ),
  }
}
