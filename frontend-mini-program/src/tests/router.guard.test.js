/**
 * 路由登录门禁一致性测试。
 *
 * 守的是「哪些页面需要登录」这件事与路由表不再漂移：
 * 历史实现用路径前缀白名单，写成 '/notifications'（真实路径是 '/notification'），
 * 通知中心因此长期没有门禁；同类前缀匹配还会误保护 '/notification-settings'。
 * 现在统一由 meta.requiresAuth 声明，这里机械校验声明是否落在预期的页面上。
 */
import { describe, it, expect, vi } from 'vitest'

// tests/setup.js 为了组件测试把 vue-router 换成了只含 useRouter/useRoute 的替身，
// 本文件要读真实路由表，因此在此覆盖为真实模块。
vi.mock('vue-router', async () => await vi.importActual('vue-router'))

import router from '@/router'

const AUTH_PATHS = [
  '/profile',
  '/ai',
  '/mall',
  '/exchange-orders',
  '/share',
  '/certificate/CERT-001',
  '/certificates',
  '/gamification',
  '/planets',
  '/dashboard',
  '/notification',
  '/league',
  '/points-ledger',
  '/my-impact',
  '/team-leaderboard',
  '/team-detail/12',
]

const PUBLIC_PATHS = ['/', '/login', '/trace', '/map-nearby', '/notification-settings', '/dpp-scan']

// 回收员（M 端）是另一套登录态：入口页本身必须公开，否则未登录 C 端的回收员
// 会被 C 端守卫踢到「塑链登录」页，永远看不到自己的登录框。
const VERIFIER_ENTRY = ['/verifier']
// M 端业务页要核验员令牌才进得去（meta.requiresVerifier，见 router/index.js）。
const VERIFIER_ONLY_PATHS = ['/verify-scan', '/verify-stock', '/verify-pending', '/verify-report']

function requiresAuth(path) {
  return router.resolve(path).matched.some((r) => r.meta && r.meta.requiresAuth)
}

function requiresVerifier(path) {
  return router.resolve(path).matched.some((r) => r.meta && r.meta.requiresVerifier)
}

describe('路由登录门禁', () => {
  it.each(AUTH_PATHS)('%s 需要登录', (path) => {
    expect(requiresAuth(path)).toBe(true)
  })

  it.each(PUBLIC_PATHS)('%s 保持公开可访问', (path) => {
    expect(requiresAuth(path)).toBe(false)
  })

  it.each(VERIFIER_ENTRY)('%s 是回收员入口，不得被 C 端登录门禁拦住', (path) => {
    expect(requiresAuth(path)).toBe(false)
    expect(requiresVerifier(path)).toBe(false)
  })

  it.each(VERIFIER_ONLY_PATHS)('%s 需要核验员登录（不是 C 端登录）', (path) => {
    expect(requiresVerifier(path)).toBe(true)
    expect(requiresAuth(path)).toBe(false)
  })

  it('通知中心确实被保护（历史上前缀写错导致漏保护）', () => {
    expect(requiresAuth('/notification')).toBe(true)
    expect(requiresAuth('/notification-settings')).toBe(false)
  })

  it('未知路径仍兜底回首页，不产生空白页', () => {
    expect(router.resolve('/not-a-real-page').matched[0].path).toBe('/:pathMatch(.*)*')
  })
})
