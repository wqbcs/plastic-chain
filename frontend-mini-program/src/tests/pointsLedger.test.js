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

  it('键表覆盖后端 domain/points.Sources() 全部 9 个值', () => {
    // 少一个就会出现「某类积分全显示英文码」
    const backendSources = [
      'REGISTRATION_BONUS',
      'WECHAT_LOGIN_BONUS',
      'RECYCLE_VERIFY',
      'DAILY_BONUS',
      'TASK_REWARD',
      'PLANET_UNLOCK',
      'INVITE_REWARD',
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
