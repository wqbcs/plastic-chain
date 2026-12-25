import { describe, expect, it } from 'vitest'
import { evaluateBadges, tierLabelKey } from '@/utils/badgeRules'

const BADGES = [
  { key: 'first_recycle' },
  { key: 'recycle_10' },
  { key: 'recycle_100' },
  { key: 'carbon_10kg' },
  { key: 'cert_1' },
]

function earnedMap(badges) {
  return Object.fromEntries(badges.map((b) => [b.key, b.earned]))
}

describe('evaluateBadges · 次数与重量分离', () => {
  it('recycle_10/100 按核验次数判定，与累计重量无关', () => {
    // 重量很大但只回收了 1 次：旧实现会把 10kg 当成 10 次，这里必须不发放。
    const result = evaluateBadges(BADGES, { recycledCount: 1, carbonKg: 12.5, certificates: 1 })
    expect(earnedMap(result)).toMatchObject({
      first_recycle: true,
      recycle_10: false,
      recycle_100: false,
      carbon_10kg: true,
      cert_1: true,
    })
  })

  it('次数达到 10 / 100 时分别解锁 recycle_10 与 recycle_100', () => {
    const ten = earnedMap(evaluateBadges(BADGES, { recycledCount: 10 }))
    expect(ten.recycle_10).toBe(true)
    expect(ten.recycle_100).toBe(false)

    const hundred = earnedMap(evaluateBadges(BADGES, { recycledCount: 100 }))
    expect(hundred.recycle_10).toBe(true)
    expect(hundred.recycle_100).toBe(true)
  })

  it('缺少统计字段时按 0 处理，不抛错也不误发', () => {
    const result = evaluateBadges(BADGES, {})
    expect(result.every((b) => b.earned === false)).toBe(true)
    expect(evaluateBadges(undefined, {})).toEqual([])
  })
})

describe('tierLabelKey · 段位码映射', () => {
  it('BRONZE/SILVER/GOLD 大小写不敏感映射到 trace 段位译名键', () => {
    expect(tierLabelKey('bronze')).toBe('trace.badge_bronze')
    expect(tierLabelKey('SILVER')).toBe('trace.badge_silver')
    expect(tierLabelKey('Gold')).toBe('trace.badge_gold')
  })

  it('未知段位码或空值返回 null，由调用方回退原值', () => {
    expect(tierLabelKey('PLATINUM')).toBeNull()
    expect(tierLabelKey('')).toBeNull()
    expect(tierLabelKey(undefined)).toBeNull()
  })
})
