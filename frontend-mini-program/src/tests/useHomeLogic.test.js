/**
 * useHomeLogic.test.js - Home composable 真实单元测试
 *
 * 验证首页纯业务逻辑：
 *   - 功能入口卡片配置（含 DPPScan 新增入口）
 *   - 用户问候语
 *   - 通知角标文本（最多 99+）
 *   - 积分余额计算
 *   - 碳减排单位换算
 */

import { describe, it, expect } from 'vitest'
import {
  getCards,
  getGreeting,
  getBadgeText,
  calculatePointsBalance,
  calculateCarbonTons,
} from '@/composables/useHomeLogic'

describe('getCards', () => {
  it('✓ 返回 4 个功能入口卡片', () => {
    const cards = getCards()
    expect(Array.isArray(cards)).toBe(true)
    expect(cards.length).toBe(4)
  })

  it('✓ 含 AI 回收、积分商城、溯源查询、数字护照', () => {
    const cards = getCards()
    const names = cards.map(c => c.name)
    expect(names).toContain('ai')
    expect(names).toContain('points')
    expect(names).toContain('trace')
    expect(names).toContain('dpp')
  })

  it('✓ 每个卡片含 title、desc、icon、path 字段', () => {
    const cards = getCards()
    cards.forEach(card => {
      expect(card).toHaveProperty('name')
      expect(card).toHaveProperty('title')
      expect(card).toHaveProperty('desc')
      expect(card).toHaveProperty('icon')
      expect(card).toHaveProperty('path')
    })
  })

  it('✓ DPP 卡片路径为 /dpp-scan（R17 新增）', () => {
    const cards = getCards()
    const dppCard = cards.find(c => c.name === 'dpp')
    expect(dppCard).toBeDefined()
    expect(dppCard.path).toBe('/dpp-scan')
    expect(dppCard.title).toBe('数字护照')
    expect(dppCard.desc).toBe('扫码验真·查材料')
  })
})

describe('getGreeting', () => {
  it('✓ 有昵称 → 显示"你好，{昵称}"', () => {
    expect(getGreeting('Builder')).toBe('你好，Builder')
    expect(getGreeting('张三')).toBe('你好，张三')
  })

  it('✓ 无昵称 → 显示默认欢迎语', () => {
    expect(getGreeting('')).toBe('欢迎使用塑链')
    expect(getGreeting(null)).toBe('欢迎使用塑链')
    expect(getGreeting(undefined)).toBe('欢迎使用塑链')
  })
})

describe('getBadgeText', () => {
  it('✓ 0 条未读 → "0"', () => {
    expect(getBadgeText(0)).toBe('0')
  })

  it('✓ 1-99 条 → 原样显示', () => {
    expect(getBadgeText(1)).toBe('1')
    expect(getBadgeText(42)).toBe('42')
    expect(getBadgeText(99)).toBe('99')
  })

  it('✓ 超过 99 条 → "99+"（上限）', () => {
    expect(getBadgeText(100)).toBe('99+')
    expect(getBadgeText(500)).toBe('99+')
    expect(getBadgeText(9999)).toBe('99+')
  })

  it('✓ 空值 → "0"', () => {
    expect(getBadgeText(null)).toBe('0')
    expect(getBadgeText(undefined)).toBe('0')
    expect(getBadgeText('')).toBe('0')
  })
})

describe('calculatePointsBalance', () => {
  it('✓ 正常计算：earned - spent', () => {
    expect(calculatePointsBalance(1580, 200)).toBe(1380)
  })

  it('✓ 未消费时 spent 为 0', () => {
    expect(calculatePointsBalance(1000, 0)).toBe(1000)
  })

  it('✓ 空值降级为 0', () => {
    expect(calculatePointsBalance(null, null)).toBe(0)
    expect(calculatePointsBalance(undefined, undefined)).toBe(0)
  })
})

describe('calculateCarbonTons', () => {
  it('✓ kg → tons 换算', () => {
    expect(calculateCarbonTons(1250)).toBe(1.25)
    expect(calculateCarbonTons(1000)).toBe(1.0)
  })

  it('✓ 小数 kg → tons', () => {
    expect(calculateCarbonTons(12.5)).toBe(0.0125)
  })

  it('✓ 空值降级为 0', () => {
    expect(calculateCarbonTons(null)).toBe(0)
    expect(calculateCarbonTons(undefined)).toBe(0)
    expect(calculateCarbonTons('')).toBe(0)
  })
})
