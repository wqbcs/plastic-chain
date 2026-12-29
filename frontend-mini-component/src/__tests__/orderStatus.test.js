// 订单状态口径测试。它守的是一个已经真实发生过的回归：
// 后台把回收订单状态表写成 { PENDING: '待处理', COMPLETED: '已完成' }，
// 而后端 recycling_orders 只产出 PENDING_VERIFY / VERIFIED / REJECTED / EXPIRED，
// 于是「近期订单」每行直接把 VERIFIED 这种原始大写码印在 tag 里。
import { describe, it, expect } from 'vitest'
import {
  EXCHANGE_STATUS_LABELS,
  RECYCLING_STATUS_LABELS,
  RECYCLING_STATUS_TABS,
  exchangeStatusLabel,
  exchangeStatusTag,
  pickRecyclingStatus,
  recyclingStatusLabel,
  recyclingStatusTag,
} from '@/utils/orderStatus'

// 与后端并行核过：SELECT status, COUNT(*) FROM recycling_orders GROUP BY status
// => VERIFIED / EXPIRED / REJECTED（PENDING_VERIFY 为默认值，待核验队列在用）
const BACKEND_RECYCLING = ['PENDING_VERIFY', 'VERIFIED', 'REJECTED', 'EXPIRED']
// exchange_orders：order_repository 里写入 PENDING / COMPLETED / CANCELLED
const BACKEND_EXCHANGE = ['PENDING', 'COMPLETED', 'CANCELLED']

describe('回收订单状态', () => {
  it('后端每一个真实状态都有中文文案，不允许漏', () => {
    for (const s of BACKEND_RECYCLING) {
      expect(RECYCLING_STATUS_LABELS[s], `缺 ${s} 的文案`).toBeTruthy()
      expect(recyclingStatusLabel(s)).not.toBe(s)
    }
  })

  it('文案是人话，不是原始码的回显', () => {
    expect(recyclingStatusLabel('VERIFIED')).toBe('已通过')
    expect(recyclingStatusLabel('PENDING_VERIFY')).toBe('待核验')
    expect(recyclingStatusLabel('REJECTED')).toBe('已驳回')
    // 超时要说明白，别让运营读成「被人工关闭」
    expect(recyclingStatusLabel('EXPIRED')).toBe('已关闭（超时）')
  })

  it('tag 颜色与语义对得上：通过=绿、驳回=红、超时=灰、待办=黄', () => {
    expect(recyclingStatusTag('VERIFIED')).toBe('success')
    expect(recyclingStatusTag('REJECTED')).toBe('danger')
    expect(recyclingStatusTag('EXPIRED')).toBe('info')
    expect(recyclingStatusTag('PENDING_VERIFY')).toBe('warning')
  })

  it('未知状态回退原始码而不是「未知」，保住可诊断性', () => {
    expect(recyclingStatusLabel('SOMETHING_NEW')).toBe('SOMETHING_NEW')
    expect(recyclingStatusTag('SOMETHING_NEW')).toBe('info')
    expect(recyclingStatusLabel(null)).toBe('—')
    expect(recyclingStatusLabel(undefined)).toBe('—')
  })

  it('核验审核页的页签顺序锁定：待核验在最前，是核验员每天第一眼看的东西', () => {
    expect(RECYCLING_STATUS_TABS.map((t) => t.value)).toEqual(BACKEND_RECYCLING)
  })

  // 看板行动条带 ?status=PENDING_VERIFY 跳进来，这条 URL 会被改、被收藏、被旧书签带来。
  // 脏值若直接塞给 radio-group，结果是四个页签全不选中、列表空着，没人知道该点哪个。
  it('从 URL 挑页签：合法值照用，非法/缺失/数组/非字符串一律回默认', () => {
    expect(pickRecyclingStatus('PENDING_VERIFY')).toBe('PENDING_VERIFY')
    expect(pickRecyclingStatus('EXPIRED')).toBe('EXPIRED')
    expect(pickRecyclingStatus(undefined)).toBe('PENDING_VERIFY')
    expect(pickRecyclingStatus('')).toBe('PENDING_VERIFY')
    expect(pickRecyclingStatus('PENDING')).toBe('PENDING_VERIFY') // 兑换单的状态码不是这里的页签
    expect(pickRecyclingStatus('pending_verify')).toBe('PENDING_VERIFY') // 大小写不宽容
    expect(pickRecyclingStatus(['EXPIRED', 'VERIFIED'])).toBe('EXPIRED') // ?a=1&a=2 → 取第一个
    expect(pickRecyclingStatus(42)).toBe('PENDING_VERIFY')
    expect(pickRecyclingStatus(null)).toBe('PENDING_VERIFY')
  })
})

describe('兑换订单状态', () => {
  it('后端每一个真实状态都有中文文案', () => {
    for (const s of BACKEND_EXCHANGE) {
      expect(EXCHANGE_STATUS_LABELS[s], `缺 ${s} 的文案`).toBeTruthy()
      expect(exchangeStatusLabel(s)).not.toBe(s)
    }
  })

  it('PENDING 是「待自提」而不是「待处理」：这批单已下单，等用户到点取货', () => {
    expect(exchangeStatusLabel('PENDING')).toBe('待自提')
    expect(exchangeStatusLabel('CANCELLED')).toBe('已取消')
    expect(exchangeStatusTag('CANCELLED')).toBe('info')
  })
})
