import { describe, it, expect } from 'vitest'
import {
  SOURCE_LABEL_KEYS,
  sourceTypeLabel,
  sourceTypeIcon,
  statusBadge,
  ledgerDetail,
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
describe('ledgerDetail · 流水副标题', () => {
  it('核验流水：剥掉与主标题重复的前缀，只留可复算的事实', () => {
    expect(
      ledgerDetail('RECYCLE_VERIFY', '回收核验 0.50 kg PET · 10 分/kg + 碳积分', '回收核验')
    ).toBe('0.50 kg PET · 10 分/kg + 碳积分')
  })

  it('前缀只剥「主标题 + 空格」这一种形态：没有空格就不动', () => {
    expect(ledgerDetail('EXCHANGE', '兑换 再生塑料钥匙扣 × 1', '兑换支出')).toBe('兑换 再生塑料钥匙扣 × 1')
  })

  it('description 与主标题完全相同：这一行不显示，避免整行复读', () => {
    expect(ledgerDetail('DAILY_BONUS', '每日首投加倍', '每日首投加倍')).toBe('')
  })

  it('空描述 / 全空格：返回空串，模板不渲染这一行', () => {
    expect(ledgerDetail('RECYCLE_VERIFY', '', '回收核验')).toBe('')
    expect(ledgerDetail('RECYCLE_VERIFY', '   ', '回收核验')).toBe('')
    expect(ledgerDetail('RECYCLE_VERIFY', undefined, '回收核验')).toBe('')
  })

  it('主标题为空时不做任何剥离，原样返回', () => {
    expect(ledgerDetail('EXCHANGE', '退回 再生塑料钥匙扣 × 1（订单尾号 WQP4EF）', '')).toBe(
      '退回 再生塑料钥匙扣 × 1（订单尾号 WQP4EF）'
    )
  })
})
