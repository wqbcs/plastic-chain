import { describe, it, expect } from 'vitest'
import {
  applyRenewedCode,
  deliveryStatusMeta,
  formatVerifyCode,
  isVerifyCodeExpired,
  summarizeDeliveries,
  sortByCreatedDesc,
  rejectReasonKey,
} from '../utils/delivery'

// 这层是投递记录页的全部判断逻辑：状态文案、核销码格式、过期判定、汇总、排序。
// 之前投递到核验之间没有任何界面，用户只能靠余额变化猜，所以这些判断必须站得住。

describe('deliveryStatusMeta', () => {
  it('三种真实状态各自映射到对应 tag 与词条', () => {
    expect(deliveryStatusMeta('PENDING_VERIFY')).toMatchObject({ state: 'pending', tagType: 'warning' })
    expect(deliveryStatusMeta('VERIFIED')).toMatchObject({ state: 'verified', tagType: 'success' })
    expect(deliveryStatusMeta('REJECTED')).toMatchObject({ state: 'rejected', tagType: 'danger' })
  })

  it('EXPIRED（超时自动关单）是独立一档：既不是待核验也不是未通过', () => {
    const m = deliveryStatusMeta('EXPIRED')
    expect(m.state).toBe('expired')
    expect(m.labelKey).toBe('deliveries.status_expired')
    expect(m.tagType).toBe('default')
    expect(m.raw).toBeUndefined()
  })

  it('大小写与空值不破坏判定', () => {
    expect(deliveryStatusMeta('verified').state).toBe('verified')
    expect(deliveryStatusMeta(null).state).toBe('unknown')
    expect(deliveryStatusMeta(undefined).state).toBe('unknown')
  })

  it('未知状态不编中文：保留原始值，tagType 为空（Vant 只认四个值）', () => {
    const m = deliveryStatusMeta('PARTIAL_REFUND')
    expect(m.state).toBe('unknown')
    expect(m.labelKey).toBe('')
    expect(m.raw).toBe('PARTIAL_REFUND')
    expect(m.tagType).toBe('')
  })
})

describe('formatVerifyCode', () => {
  it('6 位数字断成 3+3，念和抄都不容易错', () => {
    expect(formatVerifyCode('262698')).toBe('262 698')
    expect(formatVerifyCode(978185)).toBe('978 185')
  })

  it('非 6 位（历史数据/长度变更）原样返回，不硬套分组', () => {
    expect(formatVerifyCode('1234')).toBe('1234')
    expect(formatVerifyCode('ABC123')).toBe('ABC123')
    expect(formatVerifyCode('')).toBe('')
    expect(formatVerifyCode(null)).toBe('')
  })
})

describe('isVerifyCodeExpired', () => {
  const now = new Date('2026-12-27T10:00:00Z').getTime()

  it('到期时间在未来 = 未过期；已过去 = 过期', () => {
    expect(isVerifyCodeExpired('2026-12-27T10:10:00Z', now)).toBe(false)
    expect(isVerifyCodeExpired('2026-12-27T09:50:00Z', now)).toBe(true)
  })

  it('缺失/非法到期时间按「未过期」处理：时间解析失败不该宣判一笔有效订单作废', () => {
    expect(isVerifyCodeExpired(null, now)).toBe(false)
    expect(isVerifyCodeExpired('', now)).toBe(false)
    expect(isVerifyCodeExpired('not-a-date', now)).toBe(false)
  })
})

describe('summarizeDeliveries', () => {
  it('分别统计待核验/已核验/未通过与待落账积分', () => {
    const s = summarizeDeliveries([
      { status: 'PENDING_VERIFY', weight_kg: 1.5, pending_points: 15 },
      { status: 'PENDING_VERIFY', weight_kg: 2, pending_points: 20 },
      { status: 'VERIFIED', weight_kg: 2, influence_points: 20 },
      { status: 'REJECTED', weight_kg: 1 },
    ])
    expect(s).toMatchObject({ total: 4, pendingCount: 2, verifiedCount: 1, rejectedCount: 1, pendingPoints: 35 })
    expect(s.verifiedKg).toBe(2)
  })

  it('已关闭的单不计入待核验，否则「还有几单在等」永久虚高', () => {
    const s = summarizeDeliveries([
      { status: 'PENDING_VERIFY', weight_kg: 1, pending_points: 10 },
      { status: 'EXPIRED', weight_kg: 2, pending_points: 20 },
    ])
    expect(s).toMatchObject({ total: 2, pendingCount: 1, expiredCount: 1, pendingPoints: 10 })
    expect(s.verifiedKg).toBe(0)
  })

  it('重量按两位小数收敛，避免 0.1+0.2 这类浮点尾巴显示成 0.30000000000000004', () => {
    const s = summarizeDeliveries([
      { status: 'VERIFIED', weight_kg: 0.1 },
      { status: 'VERIFIED', weight_kg: 0.2 },
    ])
    expect(s.verifiedKg).toBe(0.3)
  })

  it('空数组与非数组安全', () => {
    expect(summarizeDeliveries([])).toMatchObject({ total: 0, pendingCount: 0, verifiedKg: 0 })
    expect(summarizeDeliveries(null)).toMatchObject({ total: 0 })
  })

  // 外部审美判决 P0 的原话：「8 条单的核销码全部过期，M 端待核验队列已改成只数有效单，
  // 这页仍把过期单数成『待核验』，学生看到的第一眼是『8 单都在流程里』，与事实矛盾。」
  it('待核验拆成「码还有效」与「码已过期」两档，头部只数前者', () => {
    const now = Date.parse('2026-12-28T12:00:00Z')
    const s = summarizeDeliveries(
      [
        { status: 'PENDING_VERIFY', verify_code_expires_at: '2026-12-28T11:50:00Z' }, // 过期
        { status: 'PENDING_VERIFY', verify_code_expires_at: '2026-12-28T12:05:00Z' }, // 还有效
        { status: 'PENDING_VERIFY' }, // 到期时间缺失 → 按未过期（宁可让用户试）
        { status: 'EXPIRED' },
      ],
      now,
    )
    expect(s).toMatchObject({
      pendingCount: 3, // 库状态层面仍是 3 笔待核验
      pendingActiveCount: 2, // 但真能拿去核销的只有 2 笔
      pendingCodeExpiredCount: 1,
      expiredCount: 1,
    })
  })

  it('没有一笔待核验时两档都归零，不会留下 undefined', () => {
    const s = summarizeDeliveries([{ status: 'VERIFIED', weight_kg: 1 }])
    expect(s.pendingActiveCount).toBe(0)
    expect(s.pendingCodeExpiredCount).toBe(0)
  })
})

describe('sortByCreatedDesc', () => {
  it('新的在前；时间缺失的排到最后而不是被当成 1970/NaN 顶到第一', () => {
    const out = sortByCreatedDesc([
      { id: 1, created_at: '2026-12-01T10:00:00Z' },
      { id: 2, created_at: '2026-12-20T10:00:00Z' },
      { id: 3 },
      { id: 4, created_at: 'oops' },
    ])
    expect(out.map((o) => o.id)).toEqual([2, 1, 3, 4])
  })

  it('不修改入参', () => {
    const input = [{ id: 1, created_at: '2026-12-01T10:00:00Z' }, { id: 2, created_at: '2026-12-02T10:00:00Z' }]
    sortByCreatedDesc(input)
    expect(input.map((o) => o.id)).toEqual([1, 2])
  })
})

describe('applyRenewedCode', () => {
  it('把新码与新的到期时间就地写回订单', () => {
    const order = { id: 5, verify_code: '111111', verify_code_expires_at: '2026-12-27T10:00:00Z' }
    const returned = applyRenewedCode(order, {
      verify_code: '222222',
      verify_code_expires_at: '2026-12-27T10:10:00Z',
    })
    expect(returned).toBe(order)
    expect(order.verify_code).toBe('222222')
    expect(order.verify_code_expires_at).toBe('2026-12-27T10:10:00Z')
  })

  it('兼容 verification_code 别名（核销路径用的字段名）', () => {
    const order = { id: 5, verify_code: '111111' }
    applyRenewedCode(order, { verification_code: '333333' })
    expect(order.verify_code).toBe('333333')
  })

  it('返回体缺字段时不得清空旧值：宁可留着旧码，也不要让卡片变成空白', () => {
    const order = { id: 5, verify_code: '111111', verify_code_expires_at: '2026-12-27T10:00:00Z' }
    applyRenewedCode(order, {})
    expect(order.verify_code).toBe('111111')
    expect(order.verify_code_expires_at).toBe('2026-12-27T10:00:00Z')
  })

  it('空参数安全', () => {
    expect(applyRenewedCode(null, { verify_code: '1' })).toBeNull()
    const order = { id: 1, verify_code: '111111' }
    expect(applyRenewedCode(order, null)).toBe(order)
  })
})

describe('rejectReasonKey', () => {
  it('四类理由码映射到申诉词条后缀', () => {
    expect(rejectReasonKey('MATERIAL_MISMATCH')).toBe('material')
    expect(rejectReasonKey('WEIGHT_DIFF')).toBe('weight')
    expect(rejectReasonKey('NOT_OFFSITE')).toBe('not_offsite')
    expect(rejectReasonKey('OTHER')).toBe('other')
  })

  it('未知码与空值回退 other，不抛错', () => {
    expect(rejectReasonKey('HACKED')).toBe('other')
    expect(rejectReasonKey('')).toBe('other')
    expect(rejectReasonKey(null)).toBe('other')
  })
})
