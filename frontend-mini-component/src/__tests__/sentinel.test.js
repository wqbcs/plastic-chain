// 哨兵值展示规则的单测。
//
// 这些规则看着是一行三元表达式，但它们决定运营在表格里读到「0」还是读到含义。
// 核验审核页曾整列显示「回收点 0」、改派审计页整列「操作员 0」，
// 而两个 0 的含义完全不同（一个是没绑点位，一个是系统自动指派）。

import { describe, it, expect } from 'vitest'
import { recoveryPointText, dispatchOperatorText } from '@/utils/sentinel'

describe('recoveryPointText - 核验审核页回收点列', () => {
  it('有绑定且有名字时显示名字（核验员按点名对账）', () => {
    expect(recoveryPointText({ recovery_point_id: 4, point_name: '兰工坪校区东门回收点' })).toBe('兰工坪校区东门回收点')
  })

  it('有绑定但没名字时退回 #ID，不显示空', () => {
    expect(recoveryPointText({ recovery_point_id: 4 })).toBe('#4')
  })

  it('0 表示投递时没选点位，明说「未绑定点位」而不是印一个 0', () => {
    expect(recoveryPointText({ recovery_point_id: 0 })).toBe('未绑定点位')
    expect(recoveryPointText({ recovery_point_id: '0' })).toBe('未绑定点位')
    expect(recoveryPointText({})).toBe('未绑定点位')
  })

  it('空行/异常值不抛错', () => {
    expect(recoveryPointText(null)).toBe('-')
    expect(recoveryPointText({ recovery_point_id: 'abc' })).toBe('未绑定点位')
    expect(recoveryPointText({ recovery_point_id: -1 })).toBe('未绑定点位')
  })
})

describe('dispatchOperatorText - 改派审计页操作员列', () => {
  it('0 表示系统自动指派', () => {
    // 页面头部说明写着「人工改派记录含操作员与备注，系统自动指派记录一并留痕」，
    // 那一列写 0 就和这句话对不上。
    expect(dispatchOperatorText({ operator_id: 0 })).toBe('系统自动')
    expect(dispatchOperatorText({})).toBe('系统自动')
    expect(dispatchOperatorText(null)).toBe('系统自动')
  })

  it('有人工改派时显示管理员 id', () => {
    expect(dispatchOperatorText({ operator_id: 3 })).toBe('管理员 #3')
  })

  it('脏值按「系统自动」处理，不把 NaN 印到屏上', () => {
    expect(dispatchOperatorText({ operator_id: 'x' })).toBe('系统自动')
    expect(dispatchOperatorText({ operator_id: -2 })).toBe('系统自动')
  })
})
