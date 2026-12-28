import api from '@/api'

/**
 * CO-1 / UX-2 就近回收点 - 接口（复用 @/api 请求层）。
 * 端点对应 backend/internal/handler/map_handler.go，返回信封 { code, message, data }。
 */

/** 回收点（backend model.RecoveryPointPublic —— C 端视图，不含负责人账号/手机号）。 */
export interface RecoveryPoint {
  id: number
  name: string
  address: string
  lat: number
  lng: number
  /**
   * 这个点位现在有没有可登录的核验员（backend 从 contact_phone + manager_user_id 派生）。
   * false 意味着用户可以在这里投料，但当场没人能核销——界面必须如实说，
   * 不能让用户白跑一趟才发现。
   */
  verifier_ready?: boolean
  opening_hours: string
  /** ACTIVE / INACTIVE。 */
  status: string
  current_stock_kg: number
  capacity_per_day_kg: number
  qr_code_url: string
  /**
   * 步行 15 分钟服务半径（米），由千舆实测等时圈面积换算的等面积半径。
   * 为 null/缺省表示该点位没做过测算，地图上不画服务圈。
   */
  service_radius_m?: number | null
  /**
   * 实际接收的材质，逗号分隔大写编码（PET,HDPE,PP）。
   * 空串/缺省 = 未登记，前端不显示这一行，不假设「什么都能收」。
   */
  accepted_materials?: string
  /** 最近一次清运时间（ISO 字符串），null 表示未登记。 */
  last_cleared_at?: string | null
  /**
   * 距上次清运的整天数，由后端按当前时间现算（Go 侧 time，不走 SQL）。
   * null 表示从未清运/未登记——前端不猜「N 天前」。
   */
  cleared_days_ago?: number | null
  created_at: string
  updated_at: string
}

/** 带距离的回收点（backend service.RecoveryPointWithDist：内嵌 RecoveryPoint + distance_m）。 */
export interface RecoveryPointWithDist extends RecoveryPoint {
  /**
   * 由后端 Go 端 haversine 计算的直线距离（米）。
   * 没有调用方坐标时为 null —— 不是 0。0 会被前端排到第一位，
   * 变成「就在你脚下」的假信息。
   */
  distance_m: number | null
}

/** 附近回收点响应。origin 为 null 表示本次请求没有携带坐标。 */
export interface NearbyResult {
  origin: { lat: number; lng: number } | null
  points: RecoveryPointWithDist[]
  count: number
}

/** openNavigation 所需的最小坐标信息。 */
export interface NavigationTarget {
  lat: number
  lng: number
  name?: string
  address?: string
}

function hasCoord(v: unknown): v is number {
  return typeof v === 'number' && Number.isFinite(v) && !(v === 0)
}

/**
 * 附近回收点 - GET /api/v1/recovery-points/near?lat=&lng=&limit=
 *
 * lat/lng 同时缺省时，后端返回不带距离的真实点位列（origin=null）。
 * 这是「定位失败」的诚实降级路径：宁可不显示距离，也不传 (0,0) 伪造距离。
 */
export async function getNearby(
  lat?: number | null,
  lng?: number | null,
  limit: number = 20
): Promise<NearbyResult> {
  const params: Record<string, number> = { limit }
  if (hasCoord(lat) && hasCoord(lng)) {
    params.lat = lat
    params.lng = lng
  }
  const res = await api.request<NearbyResult>({
    url: '/recovery-points/near',
    params,
  })
  return res.data
}

/**
 * 调起原生地图导航（UX-2 / CO-1）：微信内用 wx.openLocation 打开腾讯地图/原生地图；
 * 浏览器内退化为高德网页点位。弱网下安全 no-op。
 */
export function openNavigation(point: NavigationTarget, fallbackUrl = ''): void {
  if (typeof wx !== 'undefined' && wx.openLocation) {
    try {
      wx.openLocation({
        latitude: point.lat,
        longitude: point.lng,
        name: point.name || '回收点',
        address: point.address || '',
        scale: 16,
      })
      return
    } catch (e) {
      /* 基础库不支持/用户取消：继续走网页兜底 */
    }
  }
  if (fallbackUrl && typeof window !== 'undefined') {
    window.open(fallbackUrl, '_blank', 'noopener')
  }
}
