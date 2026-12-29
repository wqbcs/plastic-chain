import { describe, it, expect } from 'vitest'
import {
  milestoneLabelKey,
  decorateMilestones,
  nextMilestone,
  milestoneGapText,
} from '@/utils/milestones'

describe('milestones · 服务端里程碑的呈现派生', () => {
  const server = [
    { carbon_kg: 50, label: '累计减碳 50 kg', reached: false },
    { carbon_kg: 100, label: '累计减碳 100 kg', reached: false },
    { carbon_kg: 500, label: '累计减碳 500 kg', reached: false },
    { carbon_kg: 1000, label: '累计减碳 1000 kg', reached: false },
  ]

  it('按阈值升序排列，不依赖服务端顺序', () => {
    const out = decorateMilestones([...server].reverse(), 7.7)
    expect(out.map((m) => m.carbonKg)).toEqual([50, 100, 500, 1000])
  })

  it('只把第一个未达成的档位标成 isNext', () => {
    const out = decorateMilestones(server, 7.7)
    expect(out.filter((m) => m.isNext)).toHaveLength(1)
    expect(out[0].isNext).toBe(true)
    expect(out[1].isNext).toBe(false)
  })

  it('跨过一档后下一档接棒，已达成的进度封顶为 1', () => {
    const out = decorateMilestones(server, 60)
    expect(out[0].reached).toBe(true)
    expect(out[0].progress).toBe(1)
    expect(out[1].isNext).toBe(true)
    expect(out[1].gapKg).toBe(40)
    expect(out[1].progress).toBeCloseTo(0.6, 5)
  })

  it('当前值超过阈值时进度不溢出（12/10 不会出现）', () => {
    const out = decorateMilestones([{ carbon_kg: 10 }], 12)
    expect(out[0].progress).toBe(1)
  })

  it('负数/非法输入按 0 处理，不产出 NaN', () => {
    const out = decorateMilestones(server, -5)
    expect(out.every((m) => m.progress === 0)).toBe(true)
    expect(out.every((m) => Number.isFinite(m.gapKg))).toBe(true)
  })

  it('过滤掉没有有效阈值的脏项', () => {
    const out = decorateMilestones([{ carbon_kg: 0 }, { carbon_kg: null }, { carbon_kg: 50 }], 1)
    expect(out).toHaveLength(1)
  })

  it('nextMilestone 取第一个未达成，全部达成时为 null', () => {
    expect(nextMilestone(server, 7.7).carbonKg).toBe(50)
    expect(nextMilestone(server, 1200)).toBeNull()
  })

  it('gap 文案保留一位小数', () => {
    const next = nextMilestone(server, 7.7)
    expect(milestoneGapText(next)).toEqual({ gap: '42.3' })
    expect(milestoneGapText(null)).toBeNull()
  })

  it('已知档位给 i18n 键，未收录档位交给调用方回退', () => {
    expect(milestoneLabelKey(50)).toBe('profile.milestone_50')
    expect(milestoneLabelKey(1000)).toBe('profile.milestone_1000')
    expect(milestoneLabelKey(200)).toBeNull()
    expect(milestoneLabelKey(0)).toBeNull()
  })

  it('服务端返回空列表时不炸', () => {
    expect(decorateMilestones(undefined, 5)).toEqual([])
    expect(decorateMilestones([], 5)).toEqual([])
  })
})
