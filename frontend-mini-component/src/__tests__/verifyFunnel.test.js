// 核验漏斗的算法守门测试。
// 它守的是「看板上那个百分比能不能被人当真」：分母算错、缺状态没补 0、
// 未知状态混进分母导致占比加起来不是 100%，都会让运营照着错的数字去追核验。
import { describe, it, expect } from 'vitest'
import { buildVerifyFunnel } from '@/utils/verifyFunnel'

// 与真实库一致的分布：34 通过 / 0 待核验 / 18 超时 / 3 驳回
const REAL = { VERIFIED: 34, PENDING_VERIFY: 0, EXPIRED: 18, REJECTED: 3 }

describe('buildVerifyFunnel', () => {
  it('通过率 = 已通过 / 提交总量', () => {
    const f = buildVerifyFunnel(REAL)
    expect(f.total).toBe(55)
    expect(f.passRate).toBe(61.8)
    expect(f.leaked).toBe(21)
  })

  it('展示顺序按「漏斗从上往下」：先看通过，再看卡住，最后看漏掉', () => {
    const f = buildVerifyFunnel(REAL)
    expect(f.rows.map((r) => r.status)).toEqual(['VERIFIED', 'PENDING_VERIFY', 'EXPIRED', 'REJECTED'])
    expect(f.rows.map((r) => r.label)).toEqual(['已通过', '待核验', '已关闭（超时）', '已驳回'])
  })

  it('占比加起来 100%（四舍五入误差允许 0.4）', () => {
    const f = buildVerifyFunnel(REAL)
    const sum = f.rows.reduce((s, r) => s + r.pct, 0)
    expect(Math.abs(sum - 100)).toBeLessThanOrEqual(0.4)
  })

  it('只有「已通过」算入账，其余都是漏损', () => {
    const f = buildVerifyFunnel(REAL)
    expect(f.rows.filter((r) => r.credited).map((r) => r.status)).toEqual(['VERIFIED'])
  })

  it('没取到（null / undefined）返回 null，让视图明说「没取到」而不是画四个 0', () => {
    expect(buildVerifyFunnel(null)).toBeNull()
    expect(buildVerifyFunnel(undefined)).toBeNull()
  })

  it('一单都没有时 total=0、通过率 0，不出现 NaN', () => {
    const f = buildVerifyFunnel({ VERIFIED: 0, PENDING_VERIFY: 0, EXPIRED: 0, REJECTED: 0 })
    expect(f.total).toBe(0)
    expect(f.passRate).toBe(0)
    expect(f.rows.every((r) => r.pct === 0)).toBe(true)
  })

  it('库里出现未知状态码时不计入分母：否则占比加起来不等于 100%，看图的人只会以为算错了', () => {
    const f = buildVerifyFunnel({ VERIFIED: 2, EXPIRED: 2, SOMETHING_NEW: 10 })
    expect(f.total).toBe(4)
    expect(f.passRate).toBe(50)
    // 四种已知状态仍然各占一行（未知码被忽略）
    expect(f.rows.map((r) => r.status)).toEqual(['VERIFIED', 'PENDING_VERIFY', 'EXPIRED', 'REJECTED'])
  })

  it('缺某个状态也照样留一行（值为 0）：待核验=0 正是核验员要确认的「队列清空了」', () => {
    const f = buildVerifyFunnel({ VERIFIED: 1 })
    expect(f.total).toBe(1)
    expect(f.rows).toHaveLength(4)
    expect(f.rows.find((r) => r.status === 'PENDING_VERIFY').count).toBe(0)
  })
})
