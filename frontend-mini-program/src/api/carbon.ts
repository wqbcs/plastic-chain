// CO-5 碳核算口径 — C 端「碳减排怎么算的」页的数据源。
//
// 端点：GET /api/v1/open/carbon/methodology（免密钥消费者组，IP 限流 20/min）。
// 与第三方集成用的 GET /api/v1/carbon/methodology 返回同一份披露数据，
// 差别只在鉴权：消费者手机上不可能有 X-Api-Key，把口径锁在密钥后等于不披露。
//
// 为什么单独一层：页面要展示的是「因子 + 来源 + 标准版本 + 边界 + 不确定度」，
// 这些字段由后端 CarbonCoefficient 承载，前端不复制任何数字，避免两处漂移。
import { requestWithRetry } from '@/utils/request'
import { API_BASE_URL } from '@/api/base'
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
    // 免密钥消费者组：同样走匿名通道，避免无会话时被 401 分支带去登录页
    anonymous: true,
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

// ---------------------------------------------------------------------------
// 碳分享（S-04）：把「我减碳 3.4 kg」变成一条可被朋友验证的只读链接
// ---------------------------------------------------------------------------

/** 分享链接的签发结果（backend handler.mintPayload）。 */
export interface ShareLink {
  token: string
  scope: string
  ttl_seconds: number
  expires_at: string
  /** 相对路径 /share/carbon/<token>；前端用 location.origin 拼成完整链接。 */
  share_path: string
}

/** 公开分享视图：拿链接的人能看到什么，就只有什么。 */
export interface SharedCarbonView {
  carbon_kg: number
  scope: string
  expires_at: string
  share_path: string
}

/** 用户自助签发分享链接。ttlSeconds 留空走默认 7 天，服务端会夹在 [1h, 7d]。 */
export async function mintShareLink(ttlSeconds?: number): Promise<ShareLink> {
  const env = await requestEnvelope<ShareLink>({
    url: '/carbon-accounts/me/share-token',
    method: 'POST',
    data: ttlSeconds ? { ttl_seconds: ttlSeconds } : {},
  })
  return env.data
}

/** 读取分享链接里的碳数据。令牌无效/过期时后端返回 401/404，由页面转成明确提示。 */
export async function getSharedCarbon(token: string): Promise<SharedCarbonView> {
  const env = await requestEnvelope<SharedCarbonView>({
    url: `/share/carbon/${encodeURIComponent(token)}`,
    // 匿名通道：拿链接的人不是本平台用户，401 不能触发刷新与跳登录
    anonymous: true,
  })
  return env.data
}

/**
 * 把分享链接转成二维码图片地址（后端 `GET /open/qr/share-link?content=`）。
 *
 * 为什么不让前端自己生成 QR：二维码编码有纠错等级、版本、掩码等细节，
 * 自己写一遍就是重复造轮子；后端已经有 go-qrcode，且这个端点只接受本平台分享链接。
 */
export function shareQrUrl(shareUrl: string): string {
  if (!shareUrl) return ''
  return `${API_BASE_URL}/open/qr/share-link?content=${encodeURIComponent(shareUrl)}`
}
