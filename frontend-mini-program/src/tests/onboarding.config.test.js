/**
 * onboarding.config.test.js - 新手引导配置单测
 */
import { describe, it, expect } from 'vitest'
import {
  ONBOARDING_CONFIG_KEY,
  ONBOARDING_STEPS,
  DEFAULT_ONBOARDING_STEPS,
  normalizeOnboardingSteps,
} from '@/config/onboarding'

describe('onboarding 配置', () => {
  it('默认 3 步引导，字段完整', () => {
    expect(DEFAULT_ONBOARDING_STEPS).toHaveLength(3)
    for (const s of DEFAULT_ONBOARDING_STEPS) {
      expect(s).toHaveProperty('key')
      expect(s).toHaveProperty('title')
      expect(s).toHaveProperty('desc')
      expect(s).toHaveProperty('icon')
    }
  })

  it('ONBOARDING_STEPS 别名指向默认步骤', () => {
    expect(ONBOARDING_STEPS).toBe(DEFAULT_ONBOARDING_STEPS)
  })

  it('常量 key 为 onboarding.guide', () => {
    expect(ONBOARDING_CONFIG_KEY).toBe('onboarding.guide')
  })

  it('normalizeOnboardingSteps：合法数组原样规整', () => {
    const raw = [
      { key: 'a', title: 'A', desc: 'd', icon: 'x' },
      { title: 'B' },
    ]
    const out = normalizeOnboardingSteps(raw)
    expect(out).toHaveLength(2)
    expect(out[0].title).toBe('A')
    // 缺字段回退默认同位置步骤
    expect(out[1].title).toBe('B')
    expect(out[1].key).toBe(DEFAULT_ONBOARDING_STEPS[1].key)
  })

  it('normalizeOnboardingSteps：非法 JSON 字符串回退默认', () => {
    const out = normalizeOnboardingSteps('not-json')
    expect(out).toHaveLength(3)
    expect(out[0].title).toBe(DEFAULT_ONBOARDING_STEPS[0].title)
  })

  it('normalizeOnboardingSteps：空 / 非数组回退默认', () => {
    expect(normalizeOnboardingSteps(null)).toHaveLength(3)
    expect(normalizeOnboardingSteps([])).toHaveLength(3)
    expect(normalizeOnboardingSteps('')).toHaveLength(3)
  })
})
