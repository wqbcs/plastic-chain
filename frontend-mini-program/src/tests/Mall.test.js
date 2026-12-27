/**
 * 积分商城的判定规则测试 —— 测的是 utils/mall.js 里的纯函数，不是页面本身。
 *
 * 原来的四条用例（`const product = {stock: 10}; expect(product.stock).toBeGreaterThan(0)`）
 * 断言的全是自己刚写下的常量，页面逻辑怎么改都不会红，属于装饰性测试。
 * 判定抽出来之后，同样的四条覆盖位置才真的能拦住回归。
 */

import { describe, it, expect } from 'vitest'
import { redeemGate, pickupGate, requiresPickupPoint, primaryMaterial } from '../utils/mall'

describe('redeemGate - 进入详情前的门槛', () => {
  it('未登录一律先要登录：哪怕商品 0 分可兑', () => {
    // 这是真实踩到的坑：未登录时缓存没有 user，积分算出来是 0，
    // 先比积分就会把「你还没登录」说成「积分不足」。
    expect(redeemGate({ loggedIn: false, balance: 0, requiredPoints: 0 })).toBe('login')
    expect(redeemGate({ loggedIn: false, balance: 9999, requiredPoints: 100 })).toBe('login')
  })

  it('已登录但积分不足 → points', () => {
    expect(redeemGate({ loggedIn: true, balance: 600, requiredPoints: 1200 })).toBe('points')
  })

  it('刚好够分可以进（边界相等要放行）', () => {
    expect(redeemGate({ loggedIn: true, balance: 1200, requiredPoints: 1200 })).toBe('ok')
  })

  it('balance 缺失按 0 处理，不会 NaN 掉', () => {
    expect(redeemGate({ loggedIn: true, balance: undefined, requiredPoints: 0 })).toBe('ok')
    expect(redeemGate({ loggedIn: true, balance: undefined, requiredPoints: 10 })).toBe('points')
  })
})

describe('pickupGate - 提交兑换前的门槛', () => {
  it('实物必须选自提点', () => {
    expect(pickupGate({ requiresPickup: true, hasPickupPoint: false })).toBe('pickup_required')
    expect(pickupGate({ requiresPickup: true, hasPickupPoint: true })).toBe('ok')
  })

  it('虚拟权益不需要自提点', () => {
    expect(pickupGate({ requiresPickup: false, hasPickupPoint: false })).toBe('ok')
  })
})

describe('requiresPickupPoint - 供应类型判定', () => {
  it('只有 VIRTUAL 免选点', () => {
    expect(requiresPickupPoint('VIRTUAL')).toBe(false)
    expect(requiresPickupPoint('PARTNER_PICKUP')).toBe(true)
    expect(requiresPickupPoint('SELF_OP')).toBe(true)
  })

  it('空值按需要选点处理（宁可多选一次，也不提交一条没点位的实物订单）', () => {
    expect(requiresPickupPoint('')).toBe(true)
    expect(requiresPickupPoint(null)).toBe(true)
  })
})

describe('primaryMaterial - 无图占位文案', () => {
  it('只取主成分，丢掉复合配方', () => {
    expect(primaryMaterial({ material: '95% rPET + 5% 硅胶' })).toBe('95% rPET')
  })

  it('material 为空时退回商品名前 6 个字符', () => {
    expect(primaryMaterial({ material: '', name: '再生 PET 折叠收纳盒' })).toBe('再生 PET')
  })

  it('两者都没有也不会崩', () => {
    expect(primaryMaterial({})).toBe('')
    expect(primaryMaterial(null)).toBe('')
  })
})
