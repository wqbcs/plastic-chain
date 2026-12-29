// 运营看板 KPI 卡的守门测试：这一屏的数字直接决定运营的判断，
// 后端给的是原始 float（carbon 侧实测出现过 90.188），必须在这里统一成人能读的样子。
import { describe, it, expect } from 'vitest'
import { fmtInt } from '@/utils/format'
import { buildStatCards } from '@/utils/dashboardCards'

const REAL = {
  user_total: 61,
  item_total: 9,
  recovery_total: 4,
  order_total: 1,
  total_recycled_kg: 41.7,
  total_carbon_kg: 90.188,
  pending_orders: 0,
  today_orders: 0,
  recent_orders: [1, 2, 3, 4, 5],
}

describe('fmtInt', () => {
  it('计数按整数展示并加千位分隔符', () => {
    expect(fmtInt(0)).toBe('0')
    expect(fmtInt(61)).toBe('61')
    expect(fmtInt(1234)).toBe('1,234')
    expect(fmtInt(1234567)).toBe('1,234,567')
  })

  it('计数不该带小数：浮点计数量取整而不是四舍五入出假精度', () => {
    expect(fmtInt(61.9)).toBe('61')
  })

  it('取不到值显示「—」而不是 0', () => {
    expect(fmtInt(undefined)).toBe('—')
    expect(fmtInt(null)).toBe('—')
    expect(fmtInt(Number.NaN)).toBe('—')
  })
})

describe('buildStatCards：KPI 格式化', () => {
  it('碳减排的浮点残留被收敛到两位，与同屏公斤口径一致', () => {
    const cards = buildStatCards(REAL, false)
    const carbon = cards.find((c) => c.label === '碳减排(kg)')
    const recycled = cards.find((c) => c.label === '总回收量(kg)')
    expect(carbon?.value).toBe('90.19')
    expect(recycled?.value).toBe('41.70')
    // 三位小数的原始值不允许上屏
    expect(carbon?.value).not.toContain('90.188')
  })

  it('计数类卡片是整数，重量类卡片保留两位', () => {
    const cards = buildStatCards(REAL, false)
    const byLabel = Object.fromEntries(cards.map((c) => [c.label, c.value]))
    expect(byLabel['注册用户']).toBe('61')
    expect(byLabel['兑换商品']).toBe('9')
    expect(byLabel['活跃回收点']).toBe('4')
    expect(byLabel['兑换订单']).toBe('1')
    // pending_orders 口径是 recycling_orders 的 PENDING_VERIFY（回收单），
    // 不是兑换单：标签就得按回收单写，否则行动条会把运营领错一屏。
    expect(byLabel['待核验回收单']).toBe('0')
    // 今日提交：0 是真实值（今天还没人回收），不能被显示成「—」
    expect(byLabel['今日提交']).toBe('0')
  })

  it('八张卡片的顺序与标签锁定（运营看惯了的位置）', () => {
    const labels = buildStatCards(REAL, false).map((c) => c.label)
    expect(labels).toEqual([
      '注册用户',
      '兑换商品',
      '活跃回收点',
      '兑换订单',
      '总回收量(kg)',
      '碳减排(kg)',
      '待核验回收单',
      '今日提交',
    ])
  })

  it('可以按稳定 key 隐藏某项：待处理升成行动条后，网格里不该再说一遍', () => {
    const rest = buildStatCards(REAL, false, ['pending'])
    expect(rest.map((c) => c.label)).toEqual([
      '注册用户',
      '兑换商品',
      '活跃回收点',
      '兑换订单',
      '总回收量(kg)',
      '碳减排(kg)',
      '今日提交',
    ])
    // 过滤是按 key 不是按中文 label：改文案不会让这行偷偷失效
    expect(rest.some((c) => c.key === 'pending')).toBe(false)
    expect(rest.every((c) => typeof c.key === 'string' && c.key.length > 0)).toBe(true)
  })

  it('视图实际用的是两个 key：待处理与今日提交都在行动条里说过了', () => {
    const rest = buildStatCards(REAL, false, ['pending', 'today'])
    expect(rest).toHaveLength(6)
    expect(rest.map((c) => c.label)).toEqual([
      '注册用户',
      '兑换商品',
      '活跃回收点',
      '兑换订单',
      '总回收量(kg)',
      '碳减排(kg)',
    ])
  })

  it('「近期订单」这张恒等于 5 的重复卡已被「今日提交」替换', () => {
    const labels = buildStatCards(REAL, false).map((c) => c.label)
    expect(labels).not.toContain('近期订单')
    expect(labels).toContain('今日提交')
  })

  it('概览失败时整排都是「—」，不给会被人当真的 0', () => {
    const cards = buildStatCards(REAL, true)
    expect(cards.every((c) => c.value === '—')).toBe(true)
  })

  it('后端缺字段时显示「—」，不至于抛错', () => {
    const cards = buildStatCards({}, false)
    expect(cards.every((c) => c.value === '—')).toBe(true)

    // 今天真的没人提交时才显示 0
    const cardsZeroToday = buildStatCards({ today_orders: 0 }, false)
    expect(cardsZeroToday.find((c) => c.label === '今日提交')?.value).toBe('0')
    // summary 整个为空也不能炸
    expect(buildStatCards(null, false)).toHaveLength(8)
  })
})
