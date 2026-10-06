/**
 * 行为原型（archetype）分类 + 自适应挑战推荐（C 端纯函数）。
 *
 * 这是后端 `internal/domain/engagement` 的 archetype 决策层在前端的 C 端
 * 落地（层序铁律：纯决策层无 DB/时钟，前端镜像其可解释规则，使"按原型
 * 自适应换任务类型"能落在 C 端"今日推荐"卡，强化履历可感知飞轮）。
 *
 * 奥卡姆剃刀 + 避免硬编码：
 *  - 不另造后端采集面（不埋点 LeaderboardViews/BadgesEarned）——用 C 端
 *    现成 `getCenter()` 已回传的 `streak_days`（活跃代理）/ `badges`（收藏
 *    进度）/ `level_progress_kg`（减碳深度）反推信号，零新数据面。
 *  - 阈值具名常量化（非散落的魔法数字），与后端 engagement 的
 *    `ClassifyArchetype` 同一套可解释规则对齐（默认 Collector，抗动机
 *    挤出效应）。
 *  - 纯函数、无副作用、可单测（同后端 engagement 的 mutation-testable 原则）。
 */

/** 行为信号（C 端可从游戏化中心页现成数据反推，无需新采集）。 */
export interface ArchetypeSignals {
  /** 连续活跃天数代理（getCenter().streak_days）。低活跃 + 需提醒 → Casual。 */
  activeDays: number
  /** 已获徽章数代理（getCenter().badges.filter(earned).length）。收藏进度。 */
  badgesEarned: number
  /** 累计减碳 kg（getCenter().level_progress_kg）。活跃深度。 */
  carbonKg: number
}

/** 行为原型（与后端 engagement.Archetype 同枚举值，C 端消费零握手）。 */
export type Archetype = 'COMPETITOR' | 'COLLECTOR' | 'CASUAL'

/** 具名阈值常量（避免硬编码：散落魔法数字是维护陷阱）。 */
export const ARCHETYPE_THRESHOLDS = {
  /** 活跃天数 ≤ 此值 且 减碳浅（< 20kg）→ 视为低活跃 Casual。 */
  CASUAL_MAX_ACTIVE_DAYS: 2,
  /** 减碳深度 < 此值 视为浅活跃（新用户/低投入）。 */
  CASUAL_MAX_CARBON_KG: 20,
  /** 减碳达到此值 且 活跃天数 ≥ 此值 → 偏向 Competitor（投入型驱动）。 */
  COMPETITOR_MIN_CARBON_KG: 50,
  COMPETITOR_MIN_ACTIVE_DAYS: 3,
  /** 已获徽章 ≥ 此值 → 偏向 Collector（收藏驱动，最抗外在奖励挤出）。 */
  COLLECTOR_MIN_BADGES: 3,
} as const

/**
 * 从游戏化中心页数据反推行为信号（纯映射，不读 DOM/不发请求）。
 * 缺字段一律 0，保证新数据源接入时仍安全。
 */
export function signalsFromCenter(center: {
  streak_days?: number
  level_progress_kg?: number
  badges?: { earned?: boolean }[]
} | null | undefined): ArchetypeSignals {
  const c = center || {}
  return {
    activeDays: Number(c.streak_days || 0),
    badgesEarned: (c.badges || []).filter((b) => b && b.earned).length,
    carbonKg: Number(c.level_progress_kg || 0),
  }
}

/**
 * 分类行为原型（可解释、确定性、默认 Collector）。
 *
 * 优先级：
 *  1. Casual：活跃天数 ≤ 2 且减碳浅（< 20kg）——需温和引导先行动再激励。
 *  2. Competitor：减碳深（≥ 50kg）且活跃（≥ 3 天）——投入型，竞争钩子。
 *  3. Collector：已获徽章 ≥ 3 或 减碳达到 50kg——收藏驱动（默认，抗挤出）。
 *
 * 与后端 engagement.ClassifyArchetype 的默认 Collector 一致（收藏是对外在
 * 奖励依赖最低、最抗 overjustification 的钩子）。
 */
export function classifyArchetype(s: ArchetypeSignals): Archetype {
  const t = ARCHETYPE_THRESHOLDS
  if (s.activeDays <= t.CASUAL_MAX_ACTIVE_DAYS && s.carbonKg < t.CASUAL_MAX_CARBON_KG) {
    return 'CASUAL'
  }
  if (s.carbonKg >= t.COMPETITOR_MIN_CARBON_KG && s.activeDays >= t.COMPETITOR_MIN_ACTIVE_DAYS) {
    return 'COMPETITOR'
  }
  if (s.badgesEarned >= t.COLLECTOR_MIN_BADGES || s.carbonKg >= t.COMPETITOR_MIN_CARBON_KG) {
    return 'COLLECTOR'
  }
  return 'COLLECTOR'
}

/** 挑战度量（Challenge.Metric）：points / carbon。 */
export type ChallengeMetric = 'points' | 'carbon'

/** 各原型偏好的挑战度量顺序（反新奇陷阱：按原型换任务类型，不重复）。 */
export function preferredMetric(arc: Archetype): ChallengeMetric {
  switch (arc) {
    case 'COMPETITOR':
      // 投入型用户最吃"减碳量"排行榜型挑战（比拼深度）。
      return 'carbon'
    case 'COLLECTOR':
      // 收藏型用户最吃"集徽章/次数"型挑战（比拼广度）。
      return 'points'
    case 'CASUAL':
    default:
      // 低活跃用户给轻量"积分"小目标（门槛低、易达成、先动起来）。
      return 'points'
  }
}

/**
 * 推荐挑战：按原型偏好度量，把匹配的挑战排在最前（C 端"今日推荐"卡高亮）。
 * 无匹配度量挑战时回退到首个未完成的挑战（绝不空手而归）。纯函数。
 */
export function recommendChallenge<T extends { metric: string; id: number; current?: number; target?: number; completed?: boolean }>(
  arc: Archetype,
  challenges: T[],
): { challenge: T; reason: 'preferred_metric' | 'fallback' } | null {
  if (!challenges || !challenges.length) return null
  const want = preferredMetric(arc)
  // 偏好度量优先；同等偏好多条取未完成（current < target）且 target 较大者后置。
  const preferred = challenges.filter((c) => c.metric === want)
  if (preferred.length) {
    // 未完成者优先（推荐"还能做"的挑战，不是已完成的）。
    const open = preferred.filter((c) => !c.completed)
    return { challenge: open[0] || preferred[0], reason: 'preferred_metric' }
  }
  // 回退：首个未完成的任意度量挑战。
  const fallback = challenges.find((c) => !c.completed) || challenges[0]
  return { challenge: fallback, reason: 'fallback' }
}
