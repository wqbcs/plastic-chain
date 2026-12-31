/**
 * 星球解锁 - API（S44 游戏化激励系统升级）
 * 端点：GET /api/v1/planets
 */
import api from '@/api'

/** 星球数据（backend gamification.Planet）。 */
export interface Planet {
  id: number
  code: string
  name: string
  description: string
  image_url: string
  unlock_carbon_kg: number
  reward_points: number
  order: number
  is_unlocked: boolean
  unlocked_at?: string
}

/** 星球状态（backend gamification.PlanetState）。 */
export interface PlanetState {
  user_id: number
  planets: Planet[]
  current_planet: string
  next_planet_kg: number
  total_unlocked: number
}

/**
 * 获取星球解锁状态 - GET /api/v1/planets
 * 返回 PlanetState：所有星球列表 + 当前解锁状态
 */
export async function getPlanetState(): Promise<PlanetState> {
  const res = await api.request<PlanetState>({ url: '/planets' })
  return res.data
}

/**
 * 获取下一个要解锁的星球。
 * 非数组输入直接当「没有星球」处理：这个函数在 computed 里被求值，
 * 上游一旦塞进 undefined（后端空信封），`.find` 抛错会把整页渲染干掉。
 */
export function getNextPlanet(planets: Planet[]): Planet | null {
  if (!Array.isArray(planets)) return null
  return planets.find((p) => !p.is_unlocked) || null
}

/**
 * 计算星球解锁进度百分比
 */
export function calculatePlanetProgress(currentKg: number, nextPlanetKg: number): number {
  if (nextPlanetKg <= 0 || currentKg >= nextPlanetKg) return 100
  return Math.min(100, Math.round((currentKg / nextPlanetKg) * 100))
}

/** 服务端口径的解锁进度（GET /api/v1/gamification/planets/progress）。 */
export interface PlanetProgress {
  /** 0~100 */
  progress: number
  next_planet?: string
  next_planet_kg?: number
  total_carbon_kg?: number
  /** 全部星球已解锁时后端只回这一项 */
  all_unlocked?: boolean
}

/**
 * 服务端算的解锁进度。
 *
 * 页面自己也能算（calculatePlanetProgress），但「还差多少」这种话必须和服务端
 * 判定同一个口径 —— 客户端算的是「当前累计 / 下一颗门槛」，一旦后端改了门槛来源
 * （比如把核验前订单也算进去），两边就会各说各话：进度条 95%，点进去还没解锁。
 */
export async function getPlanetProgress(): Promise<PlanetProgress> {
  const res = await api.request<PlanetProgress>({ url: '/planets/progress' })
  const data: Partial<PlanetProgress> = (res && res.data) || {}
  return {
    progress: Number.isFinite(Number(data.progress)) ? Number(data.progress) : 0,
    next_planet: data.next_planet,
    next_planet_kg: Number(data.next_planet_kg) || 0,
    total_carbon_kg: Number(data.total_carbon_kg) || 0,
    all_unlocked: data.all_unlocked === true,
  }
}

/**
 * 距离解锁下一颗星球还差多少 kg（保留一位小数，负数归零）。
 *
 * 用户看进度条只能知道「大概一半」，看不出「还差 3.4 kg」——而后者才是能行动的
 * 信息（再投几次就解锁）。这条不四舍五入到整数：0.4 kg 也是要投一次的。
 */
export function planetGapKg(currentKg: number, targetKg: number): number {
  const cur = Number(currentKg) || 0
  const target = Number(targetKg) || 0
  const gap = target - cur
  if (!Number.isFinite(gap) || gap <= 0) return 0
  return Math.round(gap * 10) / 10
}
