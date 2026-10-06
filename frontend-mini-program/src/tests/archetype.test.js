import { describe, it, expect } from 'vitest'
import {
  signalsFromCenter,
  classifyArchetype,
  preferredMetric,
  recommendChallenge,
  ARCHETYPE_THRESHOLDS,
} from '@/utils/archetype'

/** 造一个挑战行（后端 Challenge 列表项 shape）。 */
function task(over = {}) {
  return { id: 1, title: 't', metric: 'points', target: 10, current: 0, completed: false, ...over }
}

describe('signalsFromCenter', () => {
  it('缺字段/空值安全回退 0（absence-is-answer）', () => {
    expect(signalsFromCenter(null)).toEqual({ activeDays: 0, badgesEarned: 0, carbonKg: 0 })
    expect(signalsFromCenter(undefined)).toEqual({ activeDays: 0, badgesEarned: 0, carbonKg: 0 })
    expect(signalsFromCenter({})).toEqual({ activeDays: 0, badgesEarned: 0, carbonKg: 0 })
  })

  it('从 center 数据反推信号：streak/badges.earned/level_progress_kg', () => {
    const center = {
      streak_days: 5,
      level_progress_kg: 60,
      badges: [{ earned: true }, { earned: true }, { earned: false }, { earned: true }],
    }
    expect(signalsFromCenter(center)).toEqual({ activeDays: 5, badgesEarned: 3, carbonKg: 60 })
  })

  it('坏数据（streak 为字符串）不崩，Number 归一', () => {
    const s = signalsFromCenter({ streak_days: '3', level_progress_kg: '12' })
    expect(s.activeDays).toBe(3)
    expect(s.carbonKg).toBe(12)
  })
})

describe('classifyArchetype', () => {
  const t = ARCHETYPE_THRESHOLDS

  it('低活跃 + 浅减碳 → CASUAL', () => {
    expect(classifyArchetype({ activeDays: 1, badgesEarned: 0, carbonKg: 5 })).toBe('CASUAL')
    expect(classifyArchetype({ activeDays: 0, badgesEarned: 0, carbonKg: 0 })).toBe('CASUAL')
  })

  it('深减碳 + 活跃 → COMPETITOR', () => {
    expect(classifyArchetype({ activeDays: 4, badgesEarned: 0, carbonKg: 80 })).toBe('COMPETITOR')
    // 边界：正好 50kg 且 3 天仍判 Competitor（>= 语义）
    expect(classifyArchetype({ activeDays: t.COMPETITOR_MIN_ACTIVE_DAYS, badgesEarned: 0, carbonKg: t.COMPETITOR_MIN_CARBON_KG })).toBe('COMPETITOR')
  })

  it('高徽章数 → COLLECTOR（收藏驱动，最抗挤出）', () => {
    expect(classifyArchetype({ activeDays: 5, badgesEarned: 5, carbonKg: 20 })).toBe('COLLECTOR')
  })

  it('默认（无任何强信号）也回退 COLLECTOR（动机挤出最安全的钩子）', () => {
    // activeDays 3 但 carbonKg 低于 casual 阈值 20？—3 天 > CASUAL_MAX(2) 故非 Casual；
    // 徽章 <3 且 carbon <50 → 落到默认 Collector。
    expect(classifyArchetype({ activeDays: 3, badgesEarned: 0, carbonKg: 30 })).toBe('COLLECTOR')
  })

  it('CASUAL 优先于后续分支（低活跃时即便徽章多也判 Casual）', () => {
    expect(classifyArchetype({ activeDays: 1, badgesEarned: 9, carbonKg: 10 })).toBe('CASUAL')
  })
})

describe('preferredMetric', () => {
  it('COMPETITOR → carbon（比拼深度）', () => {
    expect(preferredMetric('COMPETITOR')).toBe('carbon')
  })
  it('COLLECTOR → points（比拼广度/收藏）', () => {
    expect(preferredMetric('COLLECTOR')).toBe('points')
  })
  it('CASUAL → points（低门槛先动起来）', () => {
    expect(preferredMetric('CASUAL')).toBe('points')
  })
})

describe('recommendChallenge', () => {
  it('空列表返回 null（绝不空手而"无"）', () => {
    expect(recommendChallenge('COLLECTOR', [])).toBeNull()
    expect(recommendChallenge('COLLECTOR', null)).toBeNull()
  })

  it('命中偏好度量 → preferred_metric（推荐未完成者优先）', () => {
    const open = task({ id: 1, metric: 'points', completed: false })
    const done = task({ id: 2, metric: 'points', completed: true })
    const res = recommendChallenge('COLLECTOR', [done, open])
    expect(res.reason).toBe('preferred_metric')
    expect(res.challenge.id).toBe(1) // 未完成者优先，而非已完成
  })

  it('偏好度量无未完成项 → 仍标 preferred_metric 但取该度量首条（已完成兜底）', () => {
    const done = task({ id: 2, metric: 'points', completed: true })
    const res = recommendChallenge('COLLECTOR', [done])
    expect(res.reason).toBe('preferred_metric')
    expect(res.challenge.id).toBe(2)
  })

  it('无偏好度量挑战 → fallback 到首个未完成（任意度量）', () => {
    const carbonOpen = task({ id: 10, metric: 'carbon', completed: false })
    const carbonDone = task({ id: 11, metric: 'carbon', completed: true })
    const res = recommendChallenge('COMPETITOR', [carbonDone, carbonOpen])
    // COMPETITOR 偏好 carbon，这里有 carbon → preferred_metric
    expect(res.reason).toBe('preferred_metric')
    expect(res.challenge.id).toBe(10)
  })

  it('彻底无匹配度量 → fallback 回退首个未完成任意度量', () => {
    const res = recommendChallenge('COLLECTOR', [
      task({ id: 1, metric: 'orders', completed: true }),
      task({ id: 2, metric: 'orders', completed: false }),
    ])
    expect(res.reason).toBe('fallback')
    expect(res.challenge.id).toBe(2)
  })

  it('全完成时 fallback 取首条（绝不 null）', () => {
    const res = recommendChallenge('COLLECTOR', [
      task({ id: 1, metric: 'orders', completed: true }),
      task({ id: 2, metric: 'orders', completed: true }),
    ])
    expect(res.reason).toBe('fallback')
    expect(res.challenge.id).toBe(1)
  })
})
