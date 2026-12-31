/**
 * useTraceLogic.test.js - Trace composable 真实单元测试
 *
 * 验证溯源页面的纯业务逻辑：
 *   - 阶段标签映射（RECYCLING/PRODUCTION/EXCHANGE → 中文）
 *   - 徽章等级映射（BRONZE/SILVER/GOLD → 中文）
 *   - 审计动作映射（MARK/REVOKE/UPDATE → 中文）
 *   - 媒体 URL 校验（http/https vs 非法）
 *   - 日期格式化
 *   - 时间轴描述生成
 */

import { describe, it, expect } from 'vitest'
import {
  getStageLabel,
  getStageDescription,
  getBadgeLevelName,
  auditActionLabel,
  formatDateTime,
  formatDate,
  isValidMediaURL,
  createTraceState,
} from '@/composables/useTraceLogic'

describe('getStageLabel', () => {
  it('✓ RECYCLING → 回收投放', () => {
    expect(getStageLabel('RECYCLING')).toBe('🗑️ 回收投放')
  })

  it('✓ PRODUCTION → 再生生产', () => {
    expect(getStageLabel('PRODUCTION')).toBe('♻️ 再生生产')
  })

  it('✓ EXCHANGE → 兑换领取', () => {
    expect(getStageLabel('EXCHANGE')).toBe('🎁 兑换领取')
  })

  it('✓ 未知阶段 → 原样返回（防御性）', () => {
    expect(getStageLabel('UNKNOWN')).toBe('UNKNOWN')
  })
})

describe('getStageDescription', () => {
  it('✓ RECYCLING 生成 source_station | material_type', () => {
    const stage = { stage: 'RECYCLING', source_station: 'A站', material_type: 'rPET' }
    expect(getStageDescription(stage)).toBe('A站 | rPET')
  })

  it('✓ PRODUCTION 生成 merchant_name | batch_code', () => {
    const stage = { stage: 'PRODUCTION', merchant_name: '工厂X', batch_code: 'BATCH-001' }
    expect(getStageDescription(stage)).toBe('工厂X | BATCH-001')
  })

  it('✓ EXCHANGE 生成 pickup_point', () => {
    const stage = { stage: 'EXCHANGE', pickup_point: '社区回收点' }
    expect(getStageDescription(stage)).toBe('社区回收点')
  })

  it('✓ 空字段静默降级（空字符串）', () => {
    const stage = { stage: 'RECYCLING', source_station: '', material_type: '' }
    expect(getStageDescription(stage)).toBe(' | ')
  })
})

describe('getBadgeLevelName', () => {
  it('✓ BRONZE → 青铜守护者', () => {
    expect(getBadgeLevelName('BRONZE')).toBe('青铜守护者')
  })

  it('✓ SILVER → 银质环保者', () => {
    expect(getBadgeLevelName('SILVER')).toBe('银质环保者')
  })

  it('✓ GOLD → 黄金循环家', () => {
    expect(getBadgeLevelName('GOLD')).toBe('黄金循环家')
  })

  it('✓ DIAMOND → 钻石零碳者', () => {
    expect(getBadgeLevelName('DIAMOND')).toBe('钻石零碳者')
  })

  it('✓ 未知等级 → 原样返回（防御性）', () => {
    expect(getBadgeLevelName('PLATINUM')).toBe('PLATINUM')
  })
})

describe('auditActionLabel', () => {
  it('✓ MARK → 标记认证', () => {
    expect(auditActionLabel('MARK')).toBe('标记认证')
  })

  it('✓ REVOKE → 撤销认证', () => {
    expect(auditActionLabel('REVOKE')).toBe('撤销认证')
  })

  it('✓ UPDATE → 更新认证', () => {
    expect(auditActionLabel('UPDATE')).toBe('更新认证')
  })

  it('✓ 未知动作 → 原样返回（防御性）', () => {
    expect(auditActionLabel('UNKNOWN')).toBe('UNKNOWN')
  })
})

describe('isValidMediaURL', () => {
  it('✓ https 合法 URL', () => {
    expect(isValidMediaURL('https://example.com/logo.png')).toBe(true)
  })

  it('✓ http 合法 URL', () => {
    expect(isValidMediaURL('http://example.com/video.mp4')).toBe(true)
  })

  it('✗ 空值返回 false', () => {
    expect(isValidMediaURL(null)).toBe(false)
    expect(isValidMediaURL(undefined)).toBe(false)
    expect(isValidMediaURL('')).toBe(false)
  })

  it('✗ 非法协议返回 false', () => {
    expect(isValidMediaURL('javascript:alert(1)')).toBe(false)
    expect(isValidMediaURL('data:text/html,<script>')).toBe(false)
    expect(isValidMediaURL('/relative/path.jpg')).toBe(false)
  })

  it('✗ 非字符串返回 false', () => {
    expect(isValidMediaURL(123)).toBe(false)
    expect(isValidMediaURL({})).toBe(false)
  })
})

describe('formatDateTime', () => {
  it('✓ 有效 ISO 日期字符串格式化', () => {
    const result = formatDateTime('2026-07-01T10:00:00Z')
    expect(result).toBeTruthy()
    expect(typeof result).toBe('string')
  })

  it('✓ 空字符串返回空字符串', () => {
    expect(formatDateTime('')).toBe('')
  })

  it('✓ null 返回空字符串', () => {
    expect(formatDateTime(null)).toBe('')
  })
})

describe('formatDate', () => {
  it('✓ 有效日期格式化', () => {
    const result = formatDate('2026-12-31')
    expect(result).toBeTruthy()
    expect(typeof result).toBe('string')
  })

  it('✓ 空日期返回"长期有效"', () => {
    expect(formatDate(null)).toBe('长期有效')
    expect(formatDate(undefined)).toBe('长期有效')
    expect(formatDate('')).toBe('长期有效')
  })

  it('✓ 无效日期返回"长期有效"', () => {
    expect(formatDate('not-a-date')).toBe('长期有效')
  })
})

describe('createTraceState', () => {
  it('✓ 返回带有默认值的 ref 对象', () => {
    const state = createTraceState()
    expect(state.traceLoading).toBeDefined()
    expect(state.traceError).toBeDefined()
    expect(state.lastCode).toBeDefined()
    expect(state.showCertDetail).toBeDefined()
    expect(state.traceLoading.value).toBe(false)
    expect(state.traceError.value).toBe(null)
    expect(state.lastCode.value).toBe('')
    expect(state.showCertDetail.value).toBe(false)
  })
})
