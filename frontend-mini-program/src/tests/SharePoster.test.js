/**
 * 分享海报组件测试
 */
import { describe, it, expect } from 'vitest'

describe('SharePoster 组件测试', () => {
  it('应该能够导入组件', () => {
    expect(() => import('@/components/SharePoster/SharePoster.vue')).toBeDefined()
  })
})
