import { describe, it, expect } from 'vitest'
import { verifierStatus, verifierGap, normalizePhone, isPlausiblePhone } from '../utils/verifier'

// 这组断言守的是「点位能不能核销」的判断口径：
// 核验员是闭环里唯一把「已投递」变成「积分」的角色，而 contact_phone 为空时
// M 端 /m/login 必 401 —— 表格若把它显示成「已配置」，运营就永远不会去修。

describe('verifierStatus', () => {
  it('手机号和管理员都在 = 可核销，label 直接给手机号', () => {
    const s = verifierStatus({ contact_phone: '13900000001', manager_user_id: 16, status: 'ACTIVE' })
    expect(s.state).toBe('bound')
    expect(s.label).toBe('13900000001')
    expect(s.tagType).toBe('success')
  })

  it('只有一半 = 绑定不完整（比没配更危险，因为看起来配过了）', () => {
    expect(verifierStatus({ manager_user_id: 16, status: 'ACTIVE' }).state).toBe('half')
    expect(verifierStatus({ contact_phone: '13900000001', manager_user_id: 0 }).state).toBe('half')
    expect(verifierStatus({ contact_phone: '  ', manager_user_id: 16 }).state).toBe('half')
  })

  it('两个都没有 = 未配置，用 danger 标记', () => {
    const s = verifierStatus({ contact_phone: '', manager_user_id: 0 })
    expect(s.state).toBe('missing')
    expect(s.tagType).toBe('danger')
  })

  it('停用点位一律 inactive：就算绑了账号也不能核销', () => {
    const s = verifierStatus({ contact_phone: '139', manager_user_id: 1, status: 'INACTIVE' })
    expect(s.state).toBe('inactive')
    expect(s.tagType).toBe('info')
  })

  it('脏输入不抛异常', () => {
    expect(verifierStatus(null).state).toBe('missing')
    expect(verifierStatus(undefined).state).toBe('missing')
    expect(verifierStatus({}).state).toBe('missing')
  })
})

describe('verifierGap', () => {
  it('统计可核销与待配置，停用点位不计入缺口', () => {
    const g = verifierGap([
      { contact_phone: '1', manager_user_id: 1 },
      { contact_phone: '', manager_user_id: 0 },
      { contact_phone: '2', manager_user_id: 0 },
      { contact_phone: '', manager_user_id: 0, status: 'INACTIVE' },
    ])
    expect(g).toEqual({ total: 4, bound: 1, blocked: 2 })
  })

  it('空数组与非数组都安全', () => {
    expect(verifierGap([])).toEqual({ total: 0, bound: 0, blocked: 0 })
    expect(verifierGap(null)).toEqual({ total: 0, bound: 0, blocked: 0 })
  })
})

describe('normalizePhone / isPlausiblePhone', () => {
  it('去掉空格与短横线，保留前导 +', () => {
    expect(normalizePhone('139 0000 0001')).toBe('13900000001')
    expect(normalizePhone('139-0000-0001')).toBe('13900000001')
    expect(normalizePhone('+86 139 0000 0001')).toBe('+8613900000001')
    // 中间的 + 属噪声，直接丢
    expect(normalizePhone('139+0000')).toBe('1390000')
  })

  it('长度 5-20 位数字才算合法（不绑死某个国家号码规则）', () => {
    expect(isPlausiblePhone('13900000001')).toBe(true)
    expect(isPlausiblePhone('12345')).toBe(true)
    expect(isPlausiblePhone('1234')).toBe(false)
    expect(isPlausiblePhone('call-me')).toBe(false)
    expect(isPlausiblePhone('')).toBe(false)
    expect(isPlausiblePhone('1'.repeat(21))).toBe(false)
  })
})
