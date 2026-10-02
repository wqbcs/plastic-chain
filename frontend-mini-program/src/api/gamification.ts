import api from '@/api'

/**
 * FE-8 游戏化中心 - 接口（复用 @/api 请求层，自动带 token + 401 刷新）。
 * 端点对应 backend/internal/handler/gamification_handler.go，返回信封 { code, message, data }。
 */

/** 成就徽章（backend service.Badge）。 */
export interface Badge {
  key: string
  name: string
  description: string
  earned: boolean
}

/** 减碳里程碑（backend service.Milestone）。 */
export interface Milestone {
  carbon_kg: number
  label: string
  reached: boolean
}

/** 游戏化中心页（backend service.GamificationCenter）。 */
export interface GamificationCenter {
  user_id: number
  /** 友好等级名（L1~L5）。 */
  level: string
  /** 原始 BRONZE/SILVER/GOLD/DIAMOND。 */
  badge_level: string
  /** 累计减碳 kg（进度条）。 */
  level_progress_kg: number
  /** 下一等级阈值 kg。 */
  next_level_kg: number
  /** 连续投放天数。 */
  streak_days: number
  /** 今日是否已是「首投加倍」。 */
  today_doubled: boolean
  badges: Badge[]
  milestones: Milestone[]
}

/** 成就动态条目（徽章与里程碑打平后的视图）。 */
export interface AchievementItem {
  key: string
  label: string
  done: boolean
}

/** 成就动态响应。 */
export interface AchievementFeed {
  level: string
  streak_days: number
  today_double: boolean
  achievements: AchievementItem[]
}

/**
 * 游戏化中心页 - GET /api/v1/gamification/center
 * 返回 GamificationCenter：level / badge_level / level_progress_kg / next_level_kg
 * / streak_days / today_doubled / badges[] / milestones[]
 */
export async function getCenter(): Promise<GamificationCenter> {
  const res = await api.request<GamificationCenter>({ url: '/gamification/center' })
  return res.data
}

/**
 * 成就动态 - GET /api/v1/gamification/achievements
 * 返回 { level, streak_days, today_double, achievements: [{ key, label, done }] }
 */
export async function getAchievements(): Promise<AchievementFeed> {
  const res = await api.request<AchievementFeed>({ url: '/gamification/achievements' })
  return res.data
}
