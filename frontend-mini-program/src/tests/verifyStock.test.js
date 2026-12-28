/**
 * 「登记库存」这一屏的数据判断测试。
 *
 * 这里守的是一种具体的坏法：库存读不到时页面印 0 kg，回收员以为这个点空了、
 * 继续往里收；或者容量字段缺失时算出「已超 34%」把人数吓了一跳。
 * 所以每条断言都对着「说不清楚的时候怎么说不说谎」。
 */
import { describe, it, expect } from 'vitest'
import zh from '@/locale/messages/zh-CN'
import {
  stockHeadline,
  capacityHeadline,
  clearedHeadline,
  overCapacityOf,
  afterSubmitText,
  formatKg,
} from '@/utils/verifyStock'

/**
 * 用真实中文词条做 t —— 传进来的是 'verifyStock.stock_now' 这种完整路径，
 * 所以要按点号下钻。缺键时回落成键名（与线上 i18n 行为一致），断言会因此挂掉，
 * 这正是我们想要的：词条被改名或被删，测试立刻发现。
 */
function t(key, params = {}) {
  const tpl = key.split('.').reduce((o, k) => (o && typeof o === 'object' ? o[k] : undefined), zh)
  if (typeof tpl !== 'string') return key
  return tpl.replace(/\{(\w+)\}/g, (_, k) => (params[k] === undefined ? `{${k}}` : String(params[k])))
}

const point = {
  id: 4,
  name: '[演示] 校园东门回收点',
  current_stock_kg: 22.7,
  capacity_per_day_kg: 30,
  last_cleared_at: '2026-12-21T07:46:30-08:00',
  cleared_days_ago: 7,
}

describe('当前库存文案', () => {
  it('加载中就说在加载，不先摆一个 0', () => {
    expect(stockHeadline(null, 'loading', t)).toBe('正在读取点位库存…')
  })

  it('读不到就说不可用', () => {
    expect(stockHeadline(null, 'unknown', t)).toBe('库存数据暂不可用')
  })

  it('有值就印值，且 22.70 印成 22.7', () => {
    expect(stockHeadline(point, 'ready', t)).toBe('当前库存 22.7 kg')
  })

  it('字段缺失时不能说成 0 kg —— 「不知道」和「空仓」是两回事', () => {
    const text = stockHeadline({ id: 4 }, 'ready', t)
    expect(text).toBe('库存数据暂不可用')
    expect(text).not.toContain('0 kg')
  })
})

describe('日容量与清运', () => {
  it('容量为 0 或缺失时不显示（0 容量是后台配置问题，不该由核验员屏幕编一个数）', () => {
    expect(capacityHeadline({ capacity_per_day_kg: 0 }, t)).toBe('')
    expect(capacityHeadline({}, t)).toBe('')
    expect(capacityHeadline(point, t)).toBe('日容量 30 kg')
  })

  it('清运天数按真实天数说，没有记录就说从未清运', () => {
    expect(clearedHeadline(point, t)).toBe('上次清运 7 天前')
    expect(clearedHeadline({ id: 4 }, t)).toBe('尚未清运过')
    expect(clearedHeadline(null, t)).toBe('')
  })
})

describe('这次入库会不会超容量', () => {
  it('没超就不吭声', () => {
    expect(overCapacityOf(point, '5', t)).toBe('')
  })

  it('超了就报出总量与容量，方便直接叫车', () => {
    const text = overCapacityOf(point, '10', t)
    expect(text).toBe('本次入库后累计 32.7 kg，已超日容量 30 kg，请安排清运')
  })

  it('数据不全时不当成「已超」吓人', () => {
    expect(overCapacityOf(null, '10', t)).toBe('')
    expect(overCapacityOf({ current_stock_kg: 22 }, '10', t)).toBe('')
    expect(overCapacityOf(point, '', t)).toBe('')
    expect(overCapacityOf(point, '0', t)).toBe('')
  })
})

describe('入库后的回显', () => {
  it('说清这次入了多少、现在一共多少', () => {
    expect(afterSubmitText(1.5, { current_stock_kg: 24.2 }, t)).toBe('已入库 1.5 kg，当前库存 24.2 kg')
  })

  it('重新读取失败时退回「库存已登记」，不编造新库存', () => {
    expect(afterSubmitText(1.5, null, t)).toBe('库存已登记')
  })
})

describe('公斤数格式', () => {
  it('去掉无意义的小数位，非法值给破折号而不是 0', () => {
    expect(formatKg(12)).toBe('12')
    expect(formatKg('12.00')).toBe('12')
    expect(formatKg(13.5)).toBe('13.5')
    expect(formatKg(13.46)).toBe('13.5')
    expect(formatKg(null)).toBe('—')
    expect(formatKg('abc')).toBe('—')
  })
})
