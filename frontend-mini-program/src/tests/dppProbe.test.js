/**
 * 公共核验的三态判定测试。
 *
 * 这一侧是「可信」唯一对外的判断：把 invalid 说成 unknown，等于替一次篡改打掩护；
 * 把 unknown 说成 valid，等于给假货盖章。所以三态必须逐条钉死。
 */

import { describe, it, expect } from 'vitest'
import {
  normalizeBatch,
  probeVerdict,
  probeDetail,
  classifyScanInput,
  batchFromTrace,
} from '../utils/dppProbe'

describe('normalizeBatch', () => {
  it('去空格并转大写（扫码枪常带尾随空格）', () => {
    expect(normalizeBatch('  sl2026pet001 ')).toBe('SL2026PET001')
  })

  it('null / undefined / 非字符串都归一成空串', () => {
    expect(normalizeBatch(null)).toBe('')
    expect(normalizeBatch(undefined)).toBe('')
    expect(normalizeBatch(123)).toBe('123')
  })
})

describe('probeVerdict - 只认服务端明确给出的判定', () => {
  it('印章与内容都为 true 才算有效', () => {
    expect(probeVerdict({ seal_valid: true, content_valid: true })).toBe('valid')
  })

  it('任一项为 false 即无效（篡改态）', () => {
    expect(probeVerdict({ seal_valid: false, content_valid: false })).toBe('invalid')
    expect(probeVerdict({ seal_valid: true, content_valid: false })).toBe('invalid')
    expect(probeVerdict({ seal_valid: false, content_valid: true })).toBe('invalid')
  })

  it('字段缺失判 unknown，绝不因为「没有 false」就当有效', () => {
    expect(probeVerdict({})).toBe('unknown')
    expect(probeVerdict({ seal_valid: true })).toBe('unknown')
    expect(probeVerdict(null)).toBe('unknown')
    expect(probeVerdict(undefined)).toBe('unknown')
    expect(probeVerdict('ok')).toBe('unknown')
  })

  it('字符串 "true" 不算布尔真（防后端序列化成字符串时放水）', () => {
    expect(probeVerdict({ seal_valid: 'true', content_valid: 'true' })).toBe('unknown')
  })
})

describe('probeDetail - 展示用的三态布尔', () => {
  it('缺失字段是 null，不是 false', () => {
    const d = probeDetail({ seal_valid: true })
    expect(d.seal).toBe(true)
    expect(d.content).toBeNull()
  })

  it('带出批次号与算法，供跳转与展示', () => {
    const d = probeDetail({
      seal_valid: true,
      content_valid: true,
      seal_algo: 'HMAC-SHA256-CHAIN-V1',
      dpp: { batch_no: 'SL2026PET001' },
    })
    expect(d.algo).toBe('HMAC-SHA256-CHAIN-V1')
    expect(d.batch).toBe('SL2026PET001')
  })

  it('非对象输入返回 null', () => {
    expect(probeDetail(null)).toBeNull()
    expect(probeDetail(42)).toBeNull()
  })
})

describe('classifyScanInput - 两套编码不能混着问', () => {
  it('溯源码按溯源处理', () => {
    expect(classifyScanInput('SL-LZ-2026-001')).toBe('trace')
    expect(classifyScanInput('  sl-lz-2026-002 ')).toBe('trace')
  })

  it('批次号按批次处理', () => {
    expect(classifyScanInput('SL2026PET001')).toBe('batch')
    expect(classifyScanInput('sl2026hdpe002')).toBe('batch')
  })

  it('空输入归为空串，让调用方给出「请先输入」而不是拿空码去查', () => {
    expect(classifyScanInput('   ')).toBe('')
    expect(classifyScanInput(null)).toBe('')
  })

  it('形似但不是溯源码的（SL-LZ 打头却没段号）仍按批次试，不硬猜', () => {
    expect(classifyScanInput('SL-LZQ')).toBe('batch')
  })
})

describe('batchFromTrace - 从溯源码换批次号', () => {
  it('顶层 batch_no 优先（真实响应就是这个形状）', () => {
    expect(batchFromTrace({ batch_no: 'SL2026PET001', producer: {} })).toBe('SL2026PET001')
  })

  it('producer 里也有时能兜住（字段挪位置不静默断）', () => {
    expect(batchFromTrace({ producer: { batch_no: 'SL2026HDPE002' } })).toBe('SL2026HDPE002')
  })

  it('顶层与 producer 都有时信顶层（避免两处不一致时随便取一个）', () => {
    expect(batchFromTrace({ batch_no: 'SL2026PET001', producer: { batch_no: 'SL2026HDPE002' } })).toBe('SL2026PET001')
  })

  it('只有空白字符要裁掉', () => {
    expect(batchFromTrace({ batch_no: ' SL2026HDPE002 ' })).toBe('SL2026HDPE002')
    expect(batchFromTrace({ batch_no: '   ' })).toBe('')
  })

  it('缺字段 / 非字符串都返回空串（没有批次就无从核验）', () => {
    expect(batchFromTrace(null)).toBe('')
    expect(batchFromTrace({})).toBe('')
    expect(batchFromTrace({ producer: {} })).toBe('')
    expect(batchFromTrace({ batch_no: 123 })).toBe('')
  })
})
