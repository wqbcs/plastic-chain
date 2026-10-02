/**
 * 碳普惠平台 - API（S43 碳普惠平台互通）
 * 端点：
 * - GET /api/v1/carbon-hub/platforms
 * - POST /api/v1/carbon-hub/connect/:platform
 * - POST /api/v1/carbon-hub/connect/:platform/complete
 * - POST /api/v1/carbon-hub/sync/:platform
 * - GET /api/v1/carbon-hub/balance/:platform
 * - GET /api/v1/carbon-hub/methodology
 */
import api from '@/api'

/** 平台类型（backend carbonhub.PlatformID）。 */
export type PlatformID = 'DIDI' | 'TENCENT_MAP' | 'ALIPAY' | 'WECHAT' | 'ELECTRIC'

/** 平台信息。 */
export interface CarbonPlatform {
  id: PlatformID
  name: string
  icon: string
  description: string
  is_connected: boolean
  last_synced_at?: string
}

/** 方法论标准。 */
export interface Methodology {
  id: string
  name: string
  code: string
  scope: string
  version: string
}

/**
 * 获取碳普惠平台列表 - GET /api/v1/carbon-hub/platforms
 */
export async function getCarbonPlatforms(): Promise<CarbonPlatform[]> {
  const res = await api.request<{ platforms: PlatformID[] }>({ url: '/carbon-hub/platforms' })
  // Map platform IDs to display objects
  const platformMap: Record<PlatformID, Omit<CarbonPlatform, 'id' | 'is_connected' | 'last_synced_at'>> = {
    DIDI: { name: '滴滴公益', icon: 'car-o', description: '绿色出行碳减排' },
    TENCENT_MAP: { name: '腾讯地图', icon: 'location-o', description: '地图定位碳足迹' },
    ALIPAY: { name: '支付宝', icon: 'shop-o', description: '绿色生活碳普惠' },
    WECHAT: { name: '微信', icon: 'weixin', description: '微信绿色出行' },
    ELECTRIC: { name: '国家电网', icon: 'battery-full-o', description: '绿色用电碳减排' },
  }
  return Object.entries(platformMap).map(([id, info]) => ({
    id: id as PlatformID,
    ...info,
    is_connected: false,
  }))
}

/**
 * 连接第三方平台 - POST /api/v1/carbon-hub/connect/:platform
 */
export async function connectPlatform(platform: PlatformID): Promise<{ auth_url: string; platform: PlatformID }> {
  const res = await api.request<{ auth_url: string; platform: PlatformID }>({
    url: `/carbon-hub/connect/${platform}`,
    method: 'POST',
  })
  return res.data
}

/**
 * 完成平台连接 - POST /api/v1/carbon-hub/connect/:platform/complete
 */
export async function completeConnection(platform: PlatformID, code: string): Promise<{ message: string }> {
  const res = await api.request<{ message: string }>({
    url: `/carbon-hub/connect/${platform}/complete`,
    method: 'POST',
    data: { code },
  })
  return res.data
}

/**
 * 同步碳记录 - POST /api/v1/carbon-hub/sync/:platform
 */
export async function syncCarbonRecords(platform: PlatformID, from: string, to: string): Promise<{ message: string; records_synced: number }> {
  const res = await api.request<{ message: string; records_synced: number }>({
    url: `/carbon-hub/sync/${platform}`,
    method: 'POST',
    data: { from, to },
  })
  return res.data
}

/**
 * 获取平台碳余额 - GET /api/v1/carbon-hub/balance/:platform
 */
export async function getCarbonBalance(platform: PlatformID): Promise<{ platform: PlatformID; carbon_kg: number; points: number }> {
  const res = await api.request<{ platform: PlatformID; carbon_kg: number; points: number }>({
    url: `/carbon-hub/balance/${platform}`,
  })
  return res.data
}

/**
 * 获取方法论标准 - GET /api/v1/carbon-hub/methodology
 */
export async function getMethodologies(): Promise<Methodology[]> {
  const res = await api.request<{ methodologies: Methodology[] }>({ url: '/carbon-hub/methodology' })
  return res.data.methodologies || []
}
