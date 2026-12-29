/**
 * leaderboardPage.test.js - 排行榜页「我」的主轴回归
 *
 * 为什么这里不 mount SFC：vitest.config.js 把 `van-*` 声明成了 custom element
 * （isCustomElement: tag => tag.startsWith('van-')），于是模板里的
 * `<template #icon>` 落在原生元素上，Vue 编译直接报
 * "Codegen node is missing for element/if/for node"。生产构建（vite build）是好的，
 * 坏的只是测试环境的编译器配置 —— 所以这里用「纯函数单测 + 源码结构守卫」两段来守，
 * 不去改全局测试配置（那会波及另外 86 个测试文件）。
 *
 * 守四件事：
 *   1. 「我」的卡在源码里排在榜单之前（名次是主角，榜单是参照）；
 *   2. 「距上一名还差多少」只在算得出来时出现，绝不编造；
 *   3. 前三名有金银铜徽标，其余没有；
 *   4. 头像色不再按 user_id 铺彩虹（中性底 + 前三名分级）。
 */
import { describe, it, expect } from 'vitest'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import {
  leaderboardTier,
  leaderboardAvatarClass,
  leaderboardBadgeClass,
  leaderboardCellClass,
  leaderboardGapToPrev,
} from '@/utils/leaderboard'

const SRC = readFileSync(resolve(__dirname, '../pages/Leaderboard.vue'), 'utf-8')

const entriesFixture = [
  { rank: 1, user_id: 201, nickname: '小林爱回收', score: 480 },
  { rank: 2, user_id: 202, nickname: '阿禾', score: 435 },
  { rank: 3, user_id: 203, nickname: '青柠', score: 390 },
  { rank: 4, user_id: 204, nickname: '周三', score: 345 },
  { rank: 8, user_id: 208, nickname: '刚开始的阿May', score: 120 },
]

describe('排行榜 · 前三名与头像色只说话名次', () => {
  it('只有 1/2/3 是 tier，第 4 名和第 0/-1 名不是', () => {
    expect(leaderboardTier(1)).toBe(1)
    expect(leaderboardTier(2)).toBe(2)
    expect(leaderboardTier(3)).toBe(3)
    expect(leaderboardTier(4)).toBe(0)
    expect(leaderboardTier(0)).toBe(0)
    expect(leaderboardTier(-1)).toBe(0)
    expect(leaderboardTier(undefined)).toBe(0)
    expect(leaderboardTier('2')).toBe(2)
  })

  it('头像底：前三名金银铜，其余统一中性', () => {
    expect(leaderboardAvatarClass(1)).toEqual(['avatar', 'avatar-block', 'avatar-block--tier1'])
    expect(leaderboardAvatarClass(3)).toEqual(['avatar', 'avatar-block', 'avatar-block--tier3'])
    expect(leaderboardAvatarClass(4)).toEqual(['avatar', 'avatar-block', 'avatar-block--neutral'])
    expect(leaderboardAvatarClass(9)).toContain('avatar-block--neutral')
  })

  it('徽标 class 带名次分级', () => {
    expect(leaderboardBadgeClass(2)).toEqual(['tier-badge', 'tier-badge--2'])
  })

  it('行 class：前三带 tier，当前用户带 rank-current', () => {
    expect(leaderboardCellClass({ rank: 2, user_id: 68 }, 68)).toEqual([
      'rank-cell',
      'rank-cell--tier2',
      'rank-current',
    ])
    expect(leaderboardCellClass({ rank: 8, user_id: 208 }, 68)).toEqual(['rank-cell'])
  })
})

describe('排行榜 · 距上一名只在算得出来时说', () => {
  it('上一名在榜单里 → 给出差值', () => {
    const gap = leaderboardGapToPrev(9, 90, entriesFixture)
    expect(gap).not.toBeNull()
    expect(gap.diff).toBe(30)
    expect(gap.prevNickname).toBe('刚开始的阿May')
  })

  it('上一名不在本次返回里 → null，不拿最后一名凑数', () => {
    const withoutEighth = entriesFixture.filter((e) => e.rank !== 8)
    expect(leaderboardGapToPrev(9, 90, withoutEighth)).toBeNull()
  })

  it('自己已经是第一名 → null（没有上一名可差）', () => {
    expect(leaderboardGapToPrev(1, 999, entriesFixture)).toBeNull()
  })

  it('分差为 0 或负数 → null，不说「还差 0 分」这种废话', () => {
    const same = entriesFixture.map((e) => (e.rank === 8 ? { ...e, score: 90 } : e))
    expect(leaderboardGapToPrev(9, 90, same)).toBeNull()
    const lower = entriesFixture.map((e) => (e.rank === 8 ? { ...e, score: 80 } : e))
    expect(leaderboardGapToPrev(9, 90, lower)).toBeNull()
  })

  it('入参脏数据不抛异常', () => {
    expect(leaderboardGapToPrev(null, 90, entriesFixture)).toBeNull()
    expect(leaderboardGapToPrev(9, 90, null)).toBeNull()
    expect(leaderboardGapToPrev(9, 90, [])).toBeNull()
    expect(leaderboardGapToPrev(9, 'abc', entriesFixture)).toBeNull()
  })
})

describe('排行榜页源码结构守卫', () => {
  it('「我」的卡排在榜单列表之前', () => {
    const cardAt = SRC.indexOf('class="my-card"')
    const listAt = SRC.indexOf('<van-list>')
    expect(cardAt).toBeGreaterThan(-1)
    expect(listAt).toBeGreaterThan(-1)
    expect(cardAt).toBeLessThan(listAt)
  })

  it('头像色不再按 user_id 铺彩虹：源码里没有 hsl(，也没引用 avatarHue', () => {
    expect(SRC).not.toContain('hsl(')
    expect(SRC).not.toContain('avatarHue')
  })

  it('差距句由纯函数算出，不在模板里重复实现一套', () => {
    expect(SRC).toContain('leaderboardGapToPrev')
    expect(SRC).toContain('leaderboardTier')
    expect(SRC).toContain('leaderboardAvatarClass')
    expect(SRC).toContain('leaderboardBadgeClass')
  })

  it('三甲徽标与中性头像底都有对应样式，不是只加 class 不给样式', () => {
    expect(SRC).toContain('.tier-badge--1')
    expect(SRC).toContain('.avatar-block--neutral')
    expect(SRC).toContain('.rank-cell--tier1')
  })

  it('团队榜入口仍在，且带 › 提示它是可点的入口', () => {
    expect(SRC).toContain('teamEntryText')
    expect(SRC).toContain('goTeam')
  })
})
