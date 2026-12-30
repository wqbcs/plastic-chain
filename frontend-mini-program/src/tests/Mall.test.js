/**
 * 积分商城的判定规则测试 —— 测的是 utils/mall.js 里的纯函数，不是页面本身。
 *
 * 原来的四条用例（`const product = {stock: 10}; expect(product.stock).toBeGreaterThan(0)`）
 * 断言的全是自己刚写下的常量，页面逻辑怎么改都不会红，属于装饰性测试。
 * 判定抽出来之后，同样的四条覆盖位置才真的能拦住回归。
 */

import { describe, it, expect } from 'vitest'
import { redeemGate, pointsShortfall, tripsToAfford, pickupGate, requiresPickupPoint, primaryMaterial, pickupPointIdFor, gridColumnsFor, isSampleItem, categoryText } from '../utils/mall'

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

describe('pointsShortfall - 按钮上的差额', () => {
  it('兑得起就是 0，按钮保持「立即兑换」', () => {
    expect(pointsShortfall(80, 90)).toBe(0)
    expect(pointsShortfall(90, 90)).toBe(0)
  })

  it('兑不起给出精确差额（90 分看 260 分的收纳盒 → 差 170）', () => {
    expect(pointsShortfall(260, 90)).toBe(170)
    expect(pointsShortfall(1200, 0)).toBe(1200)
  })

  it('脏数据不产生负数或 NaN', () => {
    expect(pointsShortfall(undefined, 90)).toBe(0)
    expect(pointsShortfall(100, undefined)).toBe(100)
    expect(Number.isFinite(pointsShortfall('abc', 'xyz'))).toBe(true)
  })

  it('小数四舍五入方向对用户保守：需要向上、可用向下', () => {
    // 需要 100.2 分时按 101 算（不能因为 0.2 就放行），可用 99.9 按 99 算。
    expect(pointsShortfall(100.2, 100)).toBe(1)
    expect(pointsShortfall(100, 99.9)).toBe(1)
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

describe('pickupPointIdFor - 提交给后端的自提点 id', () => {
  it('虚拟权益一律传 0（后端按 supply_type 放行，不塞假点位）', () => {
    expect(pickupPointIdFor('VIRTUAL', null)).toBe(0)
    // 用户先前在别的商品上选过点，切到虚拟商品也不能把这个点带过去
    expect(pickupPointIdFor('VIRTUAL', { id: 7 })).toBe(0)
  })

  it('实物返回所选点位的 id；字符串 id 也转成数字', () => {
    expect(pickupPointIdFor('PARTNER_PICKUP', { id: 4 })).toBe(4)
    expect(pickupPointIdFor('SELF_OP', { id: '12' })).toBe(12)
  })

  it('实物但没选点 → 0（由 pickupGate 先拦，不会走到请求）', () => {
    expect(pickupPointIdFor('PARTNER_PICKUP', null)).toBe(0)
    expect(pickupPointIdFor('PARTNER_PICKUP', {})).toBe(0)
    expect(pickupPointIdFor('PARTNER_PICKUP', { id: 'abc' })).toBe(0)
  })
})

describe('gridColumnsFor - 商品栅格列数', () => {
  it('390 宽的手机排两列（旧的三列会把按钮压成两行）', () => {
    expect(gridColumnsFor(390)).toBe(2)
    expect(gridColumnsFor(375)).toBe(2)
  })

  it('超窄屏也不少于两列（一列会让卡片拉成巨幅）', () => {
    expect(gridColumnsFor(320)).toBe(2)
    expect(gridColumnsFor(0)).toBe(2)
    expect(gridColumnsFor(undefined)).toBe(2)
  })

  it('平板/桌面按可用宽度加到三列、四列封顶', () => {
    expect(gridColumnsFor(768)).toBe(4)
    expect(gridColumnsFor(640)).toBe(3)
    expect(gridColumnsFor(2000)).toBe(4)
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

describe('isSampleItem - 示例商品判定', () => {
  it('只看 data_source，不看名字前缀', () => {
    // 商城首屏曾经 7 件全叫「[演示] xxx」——内部标记印在商品名上，用户直接判定商城是假的。
    // 现在标记进列，名字回归纯文案：前缀不该再有任何判定作用。
    expect(isSampleItem({ data_source: 'DEMO' })).toBe(true)
    expect(isSampleItem({ data_source: 'REAL' })).toBe(false)
    expect(isSampleItem({ data_source: '' })).toBe(false)
    expect(isSampleItem({ name: '[演示] 钥匙扣' })).toBe(false)
  })

  it('缺字段/空对象不抛错（老接口字段缺失时按真实商品展示，不误标示例）', () => {
    expect(isSampleItem(null)).toBe(false)
    expect(isSampleItem(undefined)).toBe(false)
    expect(isSampleItem({})).toBe(false)
  })
})


describe('categoryText - 商品详情的品类文案', () => {
  it('优先二级类目中文名（后端 AfterFind 派生）', () => {
    // 曾经这里显示的是 category_l2 || category，用户看到的是 ART / KEYCHAIN 这种内部码。
    expect(categoryText({ category: 'ART', category_l2: 'KEYCHAIN', category_label: '文创周边', category_l2_label: '钥匙扣' })).toBe('钥匙扣')
  })

  it('没有二级类目时用一级类目中文名', () => {
    expect(categoryText({ category: 'OFFICE', category_l2: '', category_label: '办公用品', category_l2_label: '' })).toBe('办公用品')
  })

  it('label 缺失（老接口/旧缓存结构）回落原始码，不编造品类名', () => {
    expect(categoryText({ category: 'HOME', category_l2: 'KITCHEN' })).toBe('KITCHEN')
    expect(categoryText({ category: 'HOME', category_l2: '' })).toBe('HOME')
  })

  it('两者都空时返回空串，不显示 undefined', () => {
    expect(categoryText({})).toBe('')
    expect(categoryText(null)).toBe('')
  })
})

describe('tripsToAfford · 差额换算成还要投几趟', () => {
  it('差额 ÷ 每趟到账分，向上取整', () => {
    expect(tripsToAfford(170, 10)).toBe(17)
    expect(tripsToAfford(25, 10)).toBe(3)
    expect(tripsToAfford(20, 10)).toBe(2)
  })

  it('差额已够 / 无差额返回 0', () => {
    expect(tripsToAfford(0, 10)).toBe(0)
    expect(tripsToAfford(-5, 10)).toBe(0)
  })

  it('每趟分值缺失或非正数时返回 0，不编假精度', () => {
    expect(tripsToAfford(170, 0)).toBe(0)
    expect(tripsToAfford(170, -1)).toBe(0)
    expect(tripsToAfford(170, undefined)).toBe(0)
    expect(tripsToAfford(NaN, 10)).toBe(0)
  })
})