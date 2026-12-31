// 批次护照证据徽标的守门测试。
// 这些徽标决定运营敢不敢把一本护照拿给评委/客户看，错一格的后果是
// 「页面说已盖章，验证端点说不通过」——比没有徽标更糟。
import { describe, it, expect } from 'vitest'
import {
  certBadge,
  eidasBadge,
  evidenceBadges,
  layerText,
  registryBadge,
  ruleLabel,
  sealBadge,
  signatureText,
} from '@/utils/passport'

describe('sealBadge', () => {
  it('有印章哈希 → 已盖章（success）', () => {
    const b = sealBadge({ seal_hash: 'abc123', status: 'DONE' })
    expect(b.label).toBe('已盖章')
    expect(b.type).toBe('success')
  })

  it('批次已完成却没有印章 → 缺印章（danger），不能显示成「待盖章」', () => {
    for (const status of ['DONE', 'SHIPPED']) {
      const b = sealBadge({ status })
      expect(b.label).toBe('缺印章')
      expect(b.type).toBe('danger')
      expect(b.hint).toContain('重签')
    }
  })

  it('批次未完成 → 待盖章（info），这是正常时序而不是缺陷', () => {
    const b = sealBadge({ status: 'PENDING' })
    expect(b.label).toBe('待盖章')
    expect(b.type).toBe('info')
  })
})

describe('eidasBadge', () => {
  it('有 eIDAS 印章 → 已加盖', () => {
    expect(eidasBadge({ eidas_seal_hash: 'sig' }).type).toBe('success')
  })

  it('没有时是 info 而不是 danger：纯国内部署不该被标红', () => {
    const b = eidasBadge({})
    expect(b.type).toBe('info')
    expect(b.label).toBe('无 eIDAS')
  })
})

describe('registryBadge / certBadge', () => {
  it('未注册 DPP 时提示「对外声明前必须完成」', () => {
    const b = registryBadge({})
    expect(b.type).toBe('info')
    expect(b.hint).toContain('已注册')
  })

  it('证书类型进标签，编号进悬停说明', () => {
    const b = certBadge({ cert_no: 'CN-2026-001', cert_type: 'GRS' })
    expect(b.label).toContain('GRS')
    expect(b.hint).toContain('CN-2026-001')
  })
})

describe('evidenceBadges', () => {
  it('顺序固定：印章 → eIDAS → DPP 注册 → 证书', () => {
    const keys = evidenceBadges({}).map((b) => b.key)
    expect(keys).toEqual(['seal', 'eidas', 'registry', 'cert'])
  })

  it('一整套齐全时四枚全绿', () => {
    const badges = evidenceBadges({
      seal_hash: 'h',
      status: 'DONE',
      eidas_seal_hash: 'e',
      registry_id: 'EU-1',
      cert_no: 'C-1',
      cert_type: 'GRS',
    })
    expect(badges.every((b) => b.type === 'success')).toBe(true)
  })
})

describe('signatureText', () => {
  it('五态各有明确文案，absent 不算失败', () => {
    expect(signatureText('valid').type).toBe('success')
    expect(signatureText('absent').type).toBe('info')
    expect(signatureText('not_configured').type).toBe('warning')
    expect(signatureText('unknown_kid').type).toBe('warning')
    expect(signatureText('invalid').type).toBe('danger')
    expect(signatureText(undefined).label).toBe('未知')
  })
})

describe('layerText', () => {
  it('扁平契约：valid 布尔结论 + eIDAS status，通过/不通过分色', () => {
    expect(layerText({ valid: true }).type).toBe('success')
    expect(layerText({ valid: false, status: 'fail' }).type).toBe('danger')
    expect(layerText({ valid: false, status: 'fail' }).label).toBe('不通过')
    expect(layerText(undefined).label).toBe('未返回')
    expect(layerText({}).label).toBe('未返回')
  })

  it('eIDAS absent（本就没盖）归 warning，不当失败标红', () => {
    expect(layerText({ valid: false, status: 'absent' }).type).toBe('warning')
  })

  it('eIDAS indeterminate（没法验）归 warning，绝不标绿', () => {
    const r = layerText({ valid: false, status: 'indeterminate' })
    expect(r.type).toBe('warning')
    expect(r.type).not.toBe('success')
  })
})

describe('ruleLabel', () => {
  it('只展示稳定的层与规则 ID 码，不回显后端英文诊断文案', () => {
    const label = ruleLabel({ id: 'schema.required.name', layer: 'content', message: 'missing required field "name"' })
    expect(label).toBe('[content] schema.required.name')
    expect(label).not.toContain('missing required field')
  })

  it('缺字段时回退占位码，不抛错', () => {
    expect(ruleLabel({})).toBe('[?] ?')
    expect(ruleLabel(undefined)).toBe('未知规则')
  })
})
