/**
 * 首页入口与路由一致性测试。
 *
 * 旧版本这里只有「3 个卡片 = 3」之类的字面量断言，看起来是绿的，
 * 但和真实页面没有任何关系。现在改为校验 @/config/homeCards 与路由表：
 * 每个入口必须能解析到真实页面（不能落到兜底重定向），且不能重复。
 */
import { describe, it, expect, vi } from 'vitest'

// tests/setup.js 的 vue-router 替身没有 createRouter，这里需要真实路由表来校验入口可达。
vi.mock('vue-router', async () => await vi.importActual('vue-router'))

import { HOME_CARDS } from '@/config/homeCards'
import { HOME_MENU } from '@/config/homeMenu'
import router from '@/router'

describe('首页功能入口', () => {
  it('每个入口都带有完整字段', () => {
    for (const card of HOME_CARDS) {
      expect(card.name, JSON.stringify(card)).toBeTruthy()
      expect(card.title).toBeTruthy()
      expect(card.desc).toBeTruthy()
      expect(card.icon).toBeTruthy()
      expect(card.path.startsWith('/')).toBe(true)
    }
  })

  it('入口 name / path 唯一，避免重复跳转', () => {
    const names = HOME_CARDS.map((c) => c.name)
    const paths = HOME_CARDS.map((c) => c.path)
    expect(new Set(names).size).toBe(names.length)
    expect(new Set(paths).size).toBe(paths.length)
  })

  it('每个入口都能命中真实路由，而不是兜底重定向', () => {
    for (const card of HOME_CARDS) {
      const resolved = router.resolve(card.path)
      expect(resolved.matched[0]?.path, `${card.path} 落到了兜底路由`).not.toBe(
        '/:pathMatch(.*)*'
      )
      expect(resolved.name, `${card.path} 没有命名路由`).toBeTruthy()
    }
  })

  it('「附近回收点」页面已有入口，不再是不可达页面', () => {
    expect(HOME_CARDS.map((c) => c.path)).toContain('/map-nearby')
  })
})

describe('「我的」抽屉二级入口', () => {
  it('每条入口都能命中真实路由，不出现静默回首页的死链', () => {
    for (const item of HOME_MENU) {
      const resolved = router.resolve(item.path)
      expect(resolved.matched[0]?.path, `${item.path} 落到了兜底路由`).not.toBe(
        '/:pathMatch(.*)*'
      )
      expect(resolved.name, `${item.path} 没有命名路由`).toBeTruthy()
    }
  })

  it('已完成的排行榜 / 证书 / 联赛 / 积分流水 / 护照 / 核验台都有入口', () => {
    const paths = HOME_MENU.map((m) => m.path)
    for (const expected of [
      '/leaderboard',
      '/certificates',
      '/gamification',
      '/league',
      '/points-ledger',
      // 投递记录：投递之后到核验之间的唯一可见界面
      '/my-deliveries',
      '/share',
      '/dpp-scan',
      // 核验链路（/verify-scan、/verify-stock、/verify-report）的唯一入口
      '/verifier',
    ]) {
      expect(paths, `缺少 ${expected} 的入口`).toContain(expected)
    }
  })

  it('入口 path 唯一，避免同一入口重复出现', () => {
    const paths = HOME_MENU.map((m) => m.path)
    expect(new Set(paths).size).toBe(paths.length)
  })
})
