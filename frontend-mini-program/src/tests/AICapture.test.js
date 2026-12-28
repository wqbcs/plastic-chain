/**
 * AICapture 的纯逻辑测试。
 *
 * 这个文件以前是四条对常量做断言的空壳（'PET' 包含在 ['PET','HDPE'] 里之类），
 * 全部永远为真、一条代码都不碰，却让「AICapture 有测试」这句话看起来成立。
 * 现在换成真正会挂的东西：手动材质清单、置信度缺失的表示、以及下单成功后
 * 「到底去哪个点、那个点能不能核销」——这三件事都直接决定用户白不白跑一趟。
 */
import { describe, it, expect, vi } from 'vitest'
import {
  MANUAL_MATERIAL_CODES,
  manualMaterialActions,
  isManualResult,
  confidencePercentOf,
  findAssignedPoint,
  assignedPointLabelOf,
  assignedPointHasNoVerifier,
} from '@/utils/capture'

/** 最小 t()：用到哪几个键就只回哪几个，缺键时回原始键（与 i18n 回落一致）。 */
function fakeT(key, params = {}) {
  const table = {
    'ai_capture.pending_assignment': '待分配',
    'ai_capture.point_no': `点位 #${params.id}`,
  }
  return table[key] || key
}

describe('手动选材质', () => {
  it('只给得出确定材质的编码，OTHER / MIXED 这种「说了等于没说」的不进清单', () => {
    expect(MANUAL_MATERIAL_CODES).toContain('PET')
    expect(MANUAL_MATERIAL_CODES).toContain('HDPE')
    expect(MANUAL_MATERIAL_CODES).not.toContain('OTHER')
    expect(MANUAL_MATERIAL_CODES).not.toContain('MIXED')
  })

  it('actions 同时带 code 和人类可读 name（选完要能落库，也要能给人看）', () => {
    const actions = manualMaterialActions(fakeT)
    expect(actions.length).toBe(MANUAL_MATERIAL_CODES.length)
    expect(actions[0].code).toBe(MANUAL_MATERIAL_CODES[0])
    expect(typeof actions[0].name).toBe('string')
    expect(actions[0].name.length).toBeGreaterThan(0)
  })

  it('手动结果没有置信度：0 与 null 是两件事，自动识别出 0% 仍算 AI 结果', () => {
    expect(isManualResult({ material_type: 'PET', confidence: null })).toBe(true)
    expect(isManualResult({ material_type: 'PET', confidence: undefined })).toBe(true)
    expect(isManualResult({ material_type: 'PET', confidence: 0 })).toBe(false)
    expect(isManualResult(null)).toBe(false)
  })

  it('置信度只认 0–1 的有限数，其余一律空（页面显示「—」而不是假 0%）', () => {
    expect(confidencePercentOf(0.87)).toBe('87')
    expect(confidencePercentOf(0)).toBe('0')
    expect(confidencePercentOf(null)).toBe('')
    expect(confidencePercentOf('abc')).toBe('')
    expect(confidencePercentOf(1.4)).toBe('')
    expect(confidencePercentOf(-0.2)).toBe('')
  })
})

describe('派单结果：去哪个点', () => {
  const candidates = [
    { point_id: 1, name: '兰工坪校区东门回收点', verifier_ready: false },
    { point_id: 3, name: '兰州西站回收点', verifier_ready: true },
  ]

  it('按 id 找回候选里的那个点位', () => {
    expect(findAssignedPoint(candidates, 3).name).toBe('兰州西站回收点')
    expect(findAssignedPoint(candidates, 99)).toBe(null)
    expect(findAssignedPoint(null, 3)).toBe(null)
  })

  it('有名字就印名字 —— 用户要走去的是地点，不是主键 #1', () => {
    expect(assignedPointLabelOf(candidates, 1, fakeT)).toBe('兰工坪校区东门回收点')
  })

  it('快照里没有这个点（没开定位）时退化成「点位 #N」，而不是裸 #1', () => {
    const label = assignedPointLabelOf([], 7, fakeT)
    expect(label).toBe('点位 #7')
    expect(label).not.toBe('#7')
  })

  it('根本没派单时说「待分配」，不print 一个 0', () => {
    expect(assignedPointLabelOf(candidates, 0, fakeT)).toBe('待分配')
  })

  it('点位没人能核销时必须报出来：这是「下单后去哪会卡住」的唯一提示', () => {
    expect(assignedPointHasNoVerifier(candidates, 1)).toBe(true)
    expect(assignedPointHasNoVerifier(candidates, 3)).toBe(false)
    // 拿不到快照 ≠ 没有核验员：不能凭「不知道」多印一句警告
    expect(assignedPointHasNoVerifier([], 1)).toBe(false)
  })
})
