import { describe, it, expect } from 'vitest'
import { daysLeft, deadlineState, gapToTarget, monthDay, parseTime, SOON_DAYS } from '@/utils/challengeMeta'

/** 与进度行同一个格式化函数：最多 1 位小数，去掉尾随 0。 */
const trim = (v, d = 1) => String(Number(Number(v).toFixed(d)))

const NOW = new Date('2026-12-28T10:00:00')

describe('challengeMeta', () => {
  it('剩余天数向上取整，剩 1 小时也算 1 天', () => {
    expect(daysLeft('2026-12-28T11:00:00', NOW)).toBe(1)
    expect(daysLeft('2026-12-29T10:00:00', NOW)).toBe(1)
    expect(daysLeft('2027-01-04T10:00:00', NOW)).toBe(7)
  })

  it('已过期一律 0，不返回负数', () => {
    expect(daysLeft('2026-12-01T10:00:00', NOW)).toBe(0)
    expect(daysLeft('2026-12-28T09:59:00', NOW)).toBe(0)
  })

  it('非法时间返回 null，调用方据此不渲染', () => {
    expect(daysLeft(null, NOW)).toBeNull()
    expect(daysLeft('', NOW)).toBeNull()
    expect(daysLeft('not-a-date', NOW)).toBeNull()
    expect(parseTime(undefined)).toBeNull()
  })

  it('四态：ended / today / soon / active 分界正确', () => {
    expect(deadlineState('2026-12-01T00:00:00', NOW)).toBe('ended')
    expect(deadlineState('2026-12-28T23:00:00', NOW)).toBe('today')
    expect(deadlineState('2026-12-31T10:00:00', NOW)).toBe('soon')
    expect(deadlineState('2027-01-20T10:00:00', NOW)).toBe('active')
    expect(deadlineState('bad', NOW)).toBe('unknown')
    // soon 的上界就是 SOON_DAYS：3 天算 soon，4 天回落 active
    expect(deadlineState('2027-01-01T10:00:00', NOW)).toBe('active')
    expect(SOON_DAYS).toBe(3)
  })

  it('月日取值与本地时区一致', () => {
    expect(monthDay('2026-12-31T12:00:00')).toEqual({ month: 12, day: 31 })
    expect(monthDay('bad')).toBeNull()
  })

  it('毫秒时间戳与 Date 都能解析', () => {
    const ms = new Date('2027-01-04T10:00:00').getTime()
    expect(daysLeft(ms, NOW)).toBe(7)
    expect(daysLeft(new Date('2027-01-04T10:00:00'), NOW)).toBe(7)
  })

  it('还差多少按屏上显示精度算：7.65/50 同屏必须加起来正好 50', () => {
    // 进度行印 7.7（四舍五入到 1 位），差额就不能拿 7.65 去减，否则 7.7+42.4=50.1
    expect(gapToTarget(7.65, 50, trim)).toBe(42.3)
    expect(Number(trim(7.65, 1)) + gapToTarget(7.65, 50, trim)).toBeCloseTo(50, 6)
    // 已达标 / 超额都不该冒出负数
    expect(gapToTarget(50, 50, trim)).toBe(0)
    expect(gapToTarget(88, 50, trim)).toBe(0)
    // 目标缺失或为 0 时不渲染差额行（由调用方判断 0）
    expect(gapToTarget(3, 0, trim)).toBe(0)
    // 整数指标不受影响
    expect(gapToTarget(90, 500, trim)).toBe(410)
  })
})
