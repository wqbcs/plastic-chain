import api from '@/api'

/**
 * CO-1 / UX-2 就近回收点 - 接口（复用 @/api 请求层）。
 * 端点对应 backend/internal/handler/map_handler.go，返回信封 { code, message, data }。
 */

/** 回收点（backend model.RecoveryPoint）。 */
export interface RecoveryPoint {
  id: number
  name: string
  address: string
  lat: number
  lng: number
  manager_user_id: number
  opening_hours: string
  /** ACTIVE / INACTIVE。 */
  status: string
  current_stock_kg: number
  capacity_per_day_kg: number
  qr_code_url: string
  created_at: string
  updated_at: string
}

/** 带距离的回收点（backend service.RecoveryPointWithDist：内嵌 RecoveryPoint + distance_m）。 */
export interface RecoveryPointWithDist extends RecoveryPoint {
  /** 由后端 Go 端 haversine 计算的直线距离（米）。 */
  distance_m: number
}

/** 附近回收点响应。 */
export interface NearbyResult {
  origin: { lat: number; lng: number }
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

/**
 * 附近回收点 - GET /api/v1/recovery-points/near?lat=&lng=&limit=
 * 返回 { origin: { lat, lng }, points: [ RecoveryPointWithDist... ], count }
 * 距离 distance_m 由后端 Go 端 haversine 计算（DB 可移植）。
 */
export async function getNearby(
  lat: number,
  lng: number,
  limit: number = 20
): Promise<NearbyResult> {
  const res = await api.request<NearbyResult>({
    url: '/recovery-points/near',
    params: { lat, lng, limit },
  })
  return res.data
}

/**
 * 调起原生地图导航（UX-2 / CO-1）：用 wx.openLocation 打开腾讯地图 App / 原生地图。
 * 零额外 SDK（docs/R12-second-wave-ARCHITECTURE.md Q2）。弱网下该函数安全 no-op。
 */
export function openNavigation(point: NavigationTarget): void {
  if (typeof wx === 'undefined' || !wx.openLocation) return
  try {
    wx.openLocation({
      latitude: point.lat,
      longitude: point.lng,
      name: point.name || '回收点',
      address: point.address || '',
      scale: 16,
    })
  } catch (e) {
    /* 忽略：用户取消或基础库不支持 */
  }
}
