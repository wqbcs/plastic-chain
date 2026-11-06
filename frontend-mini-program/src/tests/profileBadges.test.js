/**
 * profileBadges.test.js
 *
 * 个人页的徽章必须来自服务端 GET /profile/badges，前端只保留「图标/配色」映射。
 * 这里校验映射表里的 key 都真实存在于后端徽章目录，避免再次出现
 * recycle_10 / carbon_10kg 这类服务端从来没有的幽灵徽章。
 */
import { describe, it, expect } from 'vitest'
import { readFileSync, existsSync } from 'node:fs'
import { join } from 'node:path'

const FRONTEND_DIR = process.cwd()
const PAGE = join(FRONTEND_DIR, 'src', 'pages', 'UserProfile', 'UserProfile.vue')
const BADGE_SERVICE = join(FRONTEND_DIR, '..', 'backend', 'internal', 'service', 'badge_service.go')

describe('个人页徽章映射与后端目录一致', () => {
  const page = readFileSync(PAGE, 'utf8')
  const backend = existsSync(BADGE_SERVICE) ? readFileSync(BADGE_SERVICE, 'utf8') : ''

  const styled = [...page.matchAll(/^\s{2}([a-z_]+): \{ icon:/gm)].map((m) => m[1])
  const backendKeys = [...backend.matchAll(/\{Key: "([a-z_]+)"/g)].map((m) => m[1])

  it('✓ 后端徽章目录非空（防止扫描路径失效导致空断言）', () => {
    expect(backendKeys.length).toBeGreaterThan(0)
  })

  it('✓ 前端映射的每个徽章 key 都存在于后端目录', () => {
    expect(styled.length).toBeGreaterThan(0)
    const ghosts = styled.filter((k) => !backendKeys.includes(k))
    expect(ghosts, `以下映射 key 后端从未定义：\n${ghosts.join('\n')}`).toEqual([])
  })

  it('✓ 后端每个徽章都有展示样式（没有裸奔的徽章）', () => {
    const unstyled = backendKeys.filter((k) => !styled.includes(k))
    expect(unstyled, `以下后端徽章缺少图标映射：\n${unstyled.join('\n')}`).toEqual([])
  })

  it('✓ 页面不再本地推导 earned 字段', () => {
    expect(page).not.toMatch(/evaluateBadges/)
    expect(page).toMatch(/api\.getBadges\(\)/)
  })
})
