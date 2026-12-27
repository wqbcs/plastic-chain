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
  signatureState,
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

describe('signatureState - 对外签名只陈述事实', () => {
  const sig = {
    algo: 'ED25519-JCS-V1',
    kid: 'demo-2026-12',
    signed_at: '2026-12-27T00:00:00Z',
    sig: 'abc',
    public_key_url: '/open/.well-known/dpp-keys.json',
  }

  it('携带签名：present 且字段齐全', () => {
    const st = signatureState({ signatures: [sig] })
    expect(st.present).toBe(true)
    expect(st.algo).toBe('ED25519-JCS-V1')
    expect(st.kid).toBe('demo-2026-12')
    expect(st.publicKeyUrl).toBe('/open/.well-known/dpp-keys.json')
  })

  it('没有签名（历史记录）：present=false，不能因为缺字段就说「可验证」', () => {
    expect(signatureState({}).present).toBe(false)
    expect(signatureState({ signatures: [] }).present).toBe(false)
    expect(signatureState(null).present).toBe(false)
    expect(signatureState(undefined).present).toBe(false)
  })

  it('签名条目的 sig 是空串 → 视为没有签名（不冒充「携带了签名」）', () => {
    expect(signatureState({ signatures: [{ ...sig, sig: '' }] }).present).toBe(false)
    expect(signatureState({ signatures: [{ ...sig, sig: '   ' }] }).present).toBe(false)
  })

  it('多条签名取第一条带 sig 的（不因第一条残缺就判整份没有签名）', () => {
    const st = signatureState({ signatures: [{ algo: 'X' }, sig] })
    expect(st.present).toBe(true)
    expect(st.algo).toBe('ED25519-JCS-V1')
  })

  it('signatures 不是数组（后端换了形状）也不抛错', () => {
    expect(signatureState({ signatures: { algo: 'X' } }).present).toBe(false)
  })
  // 「没有签名」有三种完全不同的原因，页面不能共用一句话：
  // 平台没配密钥是部署缺口，签发在双签上线前是历史事实，kid 不认识是材料缺。
  it('state 原样搬后端结论，供页面按原因分流文案', () => {
    expect(signatureState({ signature_state: 'not_configured' }).state).toBe('not_configured')
    expect(signatureState({ signature_state: 'unknown_kid' }).state).toBe('unknown_kid')
    expect(signatureState({ signature_state: 'absent' }).state).toBe('absent')
    expect(signatureState({ signatures: [sig], signature_state: 'valid' }).state).toBe('valid')
  })

  it('后端没说 state 时给空串（按「没说」处理，不猜成 absent）', () => {
    expect(signatureState({}).state).toBe('')
    expect(signatureState(null).state).toBe('')
    expect(signatureState({ signature_state: 123 }).state).toBe('')
  })
})
