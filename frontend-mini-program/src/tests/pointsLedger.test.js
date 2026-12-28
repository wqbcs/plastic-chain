import { describe, it, expect } from 'vitest'
import {
  SOURCE_LABEL_KEYS,
  sourceTypeLabel,
  sourceTypeIcon,
  statusBadge,
} from '@/utils/pointsLedger'

const dict = {
  'points_ledger.filter_recycle_verify': '回收核验',
  'points_ledger.filter_daily_bonus': '每日首投加倍',
  'points_ledger.filter_wechat_login_bonus': '微信登录奖励',
  'points_ledger.filter_exchange': '兑换支出',
  'points_ledger.exchange_refund': '兑换退回',
  'points_ledger.status_voided': '已作废',
}
const t = (key) => dict[key] || key

describe('sourceTypeLabel', () => {
  it('后端真实来源码翻成中文', () => {
    expect(sourceTypeLabel('RECYCLE_VERIFY', t)).toBe('回收核验')
    expect(sourceTypeLabel('DAILY_BONUS', t)).toBe('每日首投加倍')
    expect(sourceTypeLabel('WECHAT_LOGIN_BONUS', t)).toBe('微信登录奖励')
    expect(sourceTypeLabel('EXCHANGE', t)).toBe('兑换支出')
  })

  it('没登记的来源回落原始码，不臆造译名', () => {
    expect(sourceTypeLabel('SOMETHING_NEW', t)).toBe('SOMETHING_NEW')
  })

  it('空值给空串', () => {
    expect(sourceTypeLabel('', t)).toBe('')
    expect(sourceTypeLabel(null, t)).toBe('')
  })

  it('EXCHANGE 按金额方向分开：花出去叫支出，退回来叫退回', () => {
    // 实拍问题：取消兑换的 +50 也写成「兑换支出 +50」，支出却在加分。
    expect(sourceTypeLabel('EXCHANGE', t, -50)).toBe('兑换支出')
    expect(sourceTypeLabel('EXCHANGE', t, 50)).toBe('兑换退回')
    // 没有金额上下文（旧调用点）保持原口径，不抛错
    expect(sourceTypeLabel('EXCHANGE', t)).toBe('兑换支出')
    // 0 元变动不算退回
    expect(sourceTypeLabel('EXCHANGE', t, 0)).toBe('兑换支出')
  })

  it('缺 exchange_refund 词条时回落原来的支出口径，不露词条键', () => {
    const noRefund = (key) => (key === 'points_ledger.exchange_refund' ? key : dict[key] || key)
    expect(sourceTypeLabel('EXCHANGE', noRefund, 50)).toBe('兑换支出')
  })

  it('键表覆盖后端 domain/points.Sources() 全部 10 个值', () => {
    // 少一个就会出现「某类积分全显示英文码」
    const backendSources = [
      'REGISTRATION_BONUS',
      'WECHAT_LOGIN_BONUS',
      'RECYCLE_VERIFY',
      'DAILY_BONUS',
      'TASK_REWARD',
      'PLANET_UNLOCK',
      'INVITE_REWARD',
      'CHALLENGE_REWARD',
      'EXCHANGE',
      'ADMIN_ADJUST',
    ]
    expect(Object.keys(SOURCE_LABEL_KEYS).sort()).toEqual(backendSources.sort())
  })
})

describe('sourceTypeIcon', () => {
  it('每种来源都有专属图标，未知才走通用图标', () => {
    expect(sourceTypeIcon('RECYCLE_VERIFY')).toBe('exchange')
    expect(sourceTypeIcon('EXCHANGE')).toBe('gift-o')
    expect(sourceTypeIcon('UNKNOWN')).toBe('balance-o')
    expect(sourceTypeIcon(undefined)).toBe('balance-o')
  })
})

describe('statusBadge', () => {
  it('只有作废/退回才出徽标', () => {
    expect(statusBadge('VOIDED', t)).toBe('已作废')
  })

  it('已入账/待结算不挂标签：余额已经把金额算进去了', () => {
    expect(statusBadge('AWAITING', t)).toBe('')
    expect(statusBadge('CREDITED', t)).toBe('')
    expect(statusBadge(undefined, t)).toBe('')
  })
})
