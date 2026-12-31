import { describe, expect, it } from 'vitest'
import { badgeIcon } from '@/utils/badgeIcons'

// 徽章图标只跟 key 走，是资料页与游戏化中心的唯一来源；未知 key 必须退回中性
// 勋章，绝不能返回 undefined（模板会把 undefined 渲染成空白图标）。
describe('badgeIcon · 图标映射与未知 key 回退', () => {
  it('已知 key 返回对应图标', () => {
    expect(badgeIcon('first_recycle')).toBe('success')
    expect(badgeIcon('heavy_recycler')).toBe('medal-o')
    expect(badgeIcon('top_ten')).toBe('star-o')
    expect(badgeIcon('inviter')).toBe('friends-o')
    expect(badgeIcon('streak_recycler')).toBe('fire-o')
  })

  it('未知/空/空值 key 退回中性勋章，不返回 undefined', () => {
    expect(badgeIcon('not_a_badge')).toBe('medal-o')
    expect(badgeIcon('')).toBe('medal-o')
    expect(badgeIcon(null)).toBe('medal-o')
    expect(badgeIcon(undefined)).toBe('medal-o')
    expect(badgeIcon()).toBe('medal-o')
  })
})
