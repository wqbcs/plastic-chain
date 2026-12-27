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
