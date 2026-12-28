/**
 * AI 拍照页兜底逻辑（手动选材质）单测。
 *
 * 为什么测这两件小事：AI 识别服务不可用时，「手动选材质」是用户唯一的出路。
 * 候选清单一旦混进 OTHER/MIXED，或者手动结果的置信度被渲染成 0%，用户与
 * 核验员都会收到假信息 —— 这两处必须钉住。
 */
import { describe, it, expect } from 'vitest'
import {
  MANUAL_MATERIAL_CODES,
  manualMaterialActions,
  isManualResult,
  confidencePercentOf,
} from '../utils/capture'

// 假的 t()：测试只关心「有没有按 feed.material.<code> 取词」，不关心译文
const fakeT = (key) => (key.startsWith('feed.material.') ? `L(${key.split('.').pop()})` : key)

describe('MANUAL_MATERIAL_CODES', () => {
  it('只给确定材质，不给 OTHER / MIXED（说了等于没说的编码帮不上派单）', () => {
    expect(MANUAL_MATERIAL_CODES).toEqual(['PET', 'HDPE', 'LDPE', 'PP', 'PS', 'PVC'])
    expect(MANUAL_MATERIAL_CODES).not.toContain('OTHER')
    expect(MANUAL_MATERIAL_CODES).not.toContain('MIXED')
  })
})

describe('manualMaterialActions', () => {
  it('每项都带 code 与走 feed.material 词条的名字', () => {
    const actions = manualMaterialActions(fakeT)
    expect(actions).toHaveLength(MANUAL_MATERIAL_CODES.length)
    expect(actions[0]).toEqual({ code: 'PET', name: 'L(PET)' })
    expect(actions.map((a) => a.code)).toEqual(MANUAL_MATERIAL_CODES)
  })

  it('缺词条时回落原始码，不会上屏一个空名字', () => {
    const actions = manualMaterialActions((key) => key)
    expect(actions[0].name).toBe('PET')
  })
})

describe('isManualResult', () => {
  it('无置信度 = 手动选择', () => {
    expect(isManualResult({ material_type: 'PET', confidence: null })).toBe(true)
    expect(isManualResult({ material_type: 'PET' })).toBe(true)
  })

  it('有置信度 = 模型识别；空结果不算手动', () => {
    expect(isManualResult({ material_type: 'PET', confidence: 0.9 })).toBe(false)
    expect(isManualResult(null)).toBe(false)
  })
})

describe('confidencePercentOf', () => {
  it('正常置信度转整数百分比', () => {
    expect(confidencePercentOf(0.87)).toBe('87')
    expect(confidencePercentOf(1)).toBe('100')
    expect(confidencePercentOf(0)).toBe('0')
  })

  it('缺失或非法值返回空串，页面显示「—」而不是伪造 0%', () => {
    expect(confidencePercentOf(null)).toBe('')
    expect(confidencePercentOf(undefined)).toBe('')
    expect(confidencePercentOf(NaN)).toBe('')
    expect(confidencePercentOf(-0.2)).toBe('')
    expect(confidencePercentOf(1.5)).toBe('')
  })
})
