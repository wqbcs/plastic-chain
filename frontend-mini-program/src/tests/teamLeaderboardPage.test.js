/**
 * teamLeaderboardPage.test.js - 团队榜单页回归守卫（不 mount SFC）
 *
 * 与 leaderboardPage.test.js 同一约束：vitest 把 `van-*` 声明为 custom element，
 * `<template #icon>` 落在原生元素上会触发 "Codegen node is missing"，故这里用
 * 「纯函数断言 + 源码结构守卫」守住本轮灵光评审落地的几条口径，不改全局测试配置。
 *
 * 守五件事：
 *   1. 榜单请求带序号守卫：连续切换指标/范围时，慢返回的过期响应不得覆盖新榜单；
 *   2. 下拉刷新走 force=true，使后端 5 分钟缓存失效；
 *   3. 加入入口受 myTeamLoaded 守卫，不向已入队用户闪现；
 *   4. /teams/mine 仅 404 才视为无团队，非 404 失败不把用户引导回加入入口；
 *   5. 我的团队无榜单条目时不兜底 D 档徽章；硬编码主题蓝不再出现；筛选器在骨架屏之外。
 */
import { describe, it, expect } from 'vitest'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { failureKind } from '@/utils/apiFailure'

const SRC = readFileSync(resolve(__dirname, '../pages/TeamLeaderboard.vue'), 'utf-8')

describe('团队榜 · 请求竞态与刷新口径', () => {
  it('请求序号守卫：过期响应被丢弃，不覆盖新榜单', () => {
    expect(SRC).toContain('let reqSeq = 0')
    expect(SRC).toContain('const seq = ++reqSeq')
    expect(SRC).toContain('seq !== reqSeq')
  })

  it('下拉刷新 force=true，绕过后端缓存拿最新数据', () => {
    expect(SRC).toContain('loadLeaderboard(true)')
  })

  it('404 才判为未入队；5xx / 断网不归入 notFound', () => {
    expect(failureKind({ status: 404 })).toBe('notFound')
    expect(failureKind({ status: 500 })).toBe('unavailable')
    expect(failureKind({ status: 0 })).toBe('unreachable')
  })

  it('非 404 失败置 myTeamError，不静默替用户判成「没队」', () => {
    expect(SRC).toContain('failureKind(err) === \'notFound\'')
    expect(SRC).toContain('myTeamError.value = true')
  })
})

describe('团队榜 · 加入入口不闪现', () => {
  it('加入卡受 myTeamLoaded 守卫，加载完成前不渲染', () => {
    expect(SRC).toContain('myTeamLoaded')
    expect(SRC).toMatch(/v-else-if="myTeamLoaded && !myTeamError"/)
  })
})

describe('团队榜 · 展示口径与令牌纪律', () => {
  it('我的团队无条目时不兜底 D 档徽章', () => {
    expect(SRC).toContain('<TierTag v-if="myTeam.entry"')
    expect(SRC).not.toContain("myTeam.entry.tier : 'D'")
  })

  it('不再硬编码 Vant 默认蓝，走主题令牌（分级徽章蓝属等级配色，不在此列）', () => {
    expect(SRC).not.toContain('active-color="#1989fa"')
    expect(SRC).not.toMatch(/\.my-team-link[^}]*#1989fa/)
    expect(SRC).toContain('active-color="var(--su-primary, #1F4D33)"')
    expect(SRC).toContain('var(--su-primary, #1F4D33)')
  })

  it('指标 tabs 与范围下拉在骨架屏之外，切换时筛选器不消失', () => {
    const tabsAt = SRC.indexOf('<van-tabs')
    const dropdownAt = SRC.indexOf('<van-dropdown-menu')
    const skeletonAt = SRC.indexOf('<SkeletonLoader')
    expect(tabsAt).toBeGreaterThan(-1)
    expect(dropdownAt).toBeGreaterThan(-1)
    expect(skeletonAt).toBeGreaterThan(-1)
    expect(tabsAt).toBeLessThan(skeletonAt)
    expect(dropdownAt).toBeLessThan(skeletonAt)
  })
})
