/**
 * teamDetailPage.test.js - 团队详情页回归守卫（不 mount SFC）
 *
 * 与 teamLeaderboardPage.test.js 同一约束：vitest 把 `van-*` 声明为 custom element，
 * `<template #icon>` 落在原生元素上会触发 "Codegen node is missing"，故这里用
 * 「纯函数断言 + 源码结构守卫」守住本轮灵光评审落地的几条口径，不改全局测试配置。
 *
 * 守六件事：
 *   1. 分享海报 v-if 挂载：赋值后必须 nextTick 再取 posterRef，取不到走失败提示而非成功；
 *   2. 「分享团队」只组装载荷提示已就绪，不冒充已生成/已复制；
 *   3. 目标接口失败（goalView=null）时整组不渲染，避免只剩孤标题；
 *   4. load() 开头重置 notFound，404 过一次后重新加载空态不残留；
 *   5. 目标窗口 end_at 缺失时只显示起算日，不拖尾「 -」；
 *   6. 头像配色/首字复用 leaderboard 共享纯函数；非等级配色不硬编码 Vant 蓝，里程碑走琥珀令牌。
 */
import { describe, it, expect } from 'vitest'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { avatarHue, avatarInitial } from '@/utils/leaderboard'

const SRC = readFileSync(resolve(__dirname, '../pages/TeamDetail.vue'), 'utf-8')

describe('团队详情 · 分享海报时序与成败口径', () => {
  it('赋完值等下一帧再取海报组件，避免同 tick posterRef 为 null', () => {
    expect(SRC).toContain('await nextTick()')
    expect(SRC).toContain('posterRef.value?.toDataURL?.()')
  })

  it('取不到 dataUrl 走失败提示，不再误报成功', () => {
    expect(SRC).toContain("showToast(t('teamGoal.share_failed'))")
    // 失败分支不得再回退到「已生成分享卡」成功文案
    const elseBranch = SRC.match(/} else \{[\s\S]*?share_copied[\s\S]*?\}/)
    expect(elseBranch).toBeNull()
  })

  it('「分享团队」只提示海报就绪，不冒充已生成', () => {
    expect(SRC).toContain("showToast(t('teamGoal.share_ready'))")
    const shareTeamBlock = SRC.match(/function onShareTeam\(\) \{[\s\S]*?\}/)
    expect(shareTeamBlock[0]).not.toContain('share_copied')
  })
})

describe('团队详情 · 目标区空态与窗口口径', () => {
  it('goalView 为 null 时目标整组不渲染，不留孤标题', () => {
    expect(SRC).toContain('<van-cell-group v-if="goalView"')
  })

  it('load() 开头重置 notFound，避免空态在重加载后残留', () => {
    const loadBlock = SRC.match(/async function load\(\) \{[\s\S]*?try \{/)
    expect(loadBlock[0]).toContain('notFound.value = false')
  })

  it('end_at 缺失/非法时只显示起算日，不拖尾分隔符', () => {
    expect(SRC).toContain('const end = fmt(g.end_at)')
    expect(SRC).toContain('if (!end) return start')
  })
})

describe('团队详情 · 头像复用与令牌纪律', () => {
  it('头像配色/首字复用 leaderboard 共享纯函数，本地不重复造算法', () => {
    expect(SRC).toContain("import { avatarHue, avatarInitial } from '@/utils/leaderboard'")
    expect(SRC).toContain('avatarHue(id)')
    expect(SRC).toContain('avatarInitial(name)')
    expect(SRC).not.toContain('(Number(id) * 47) % 360')
  })

  it('共享纯函数行为与本页预期一致', () => {
    expect(avatarHue(7)).toBe((7 * 47) % 360)
    expect(avatarInitial('绿源回收社')).toBe('绿')
    expect(avatarInitial('')).toBe('?')
  })

  it('非等级配色不硬编码 Vant 蓝；里程碑橙色走琥珀令牌', () => {
    // TIER_COLOR 内的 B 档蓝是等级配色，与 TeamLeaderboard 一致，保留。
    const tierLine = SRC.match(/const TIER_COLOR = \{[^}]*\}/)[0]
    expect(tierLine).toContain('#1989fa')
    // 其余 CSS 规则里不得再出现 #1989fa
    expect(SRC.replace(tierLine, '')).not.toContain('#1989fa')
    expect(SRC).toContain('var(--su-primary)')
    expect(SRC).toContain('color: var(--su-accent)')
  })

  it('海报载荷不带已废弃的死字段 recycles', () => {
    expect(SRC).not.toContain('recycles: 0')
  })
})
