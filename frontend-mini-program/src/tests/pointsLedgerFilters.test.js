/**
 * pointsLedgerFilters.test.js
 *
 * 积分流水的筛选器必须与后端真实写入的 source_type 完全一致：后端按精确匹配
 * 过滤，写错一个字母或沿用已废弃的类型，用户选中后只会看到空列表。
 * 这里用静态扫描做守卫，后端改了来源枚举时测试会提醒同步前端。
 */
import { describe, it, expect } from 'vitest'
import { readFileSync, readdirSync, statSync, existsSync } from 'node:fs'
import { join } from 'node:path'

const FRONTEND_DIR = process.cwd()
const BACKEND_INTERNAL = join(FRONTEND_DIR, '..', 'backend', 'internal')

function collectGoSource(dir) {
  if (!existsSync(dir)) return ''
  let out = ''
  for (const entry of readdirSync(dir)) {
    const full = join(dir, entry)
    if (statSync(full).isDirectory()) {
      out += collectGoSource(full)
    } else if (entry.endsWith('.go') && !entry.endsWith('_test.go')) {
      out += readFileSync(full, 'utf8')
    }
  }
  return out
}

describe('积分流水筛选器与后端 source_type 对齐', () => {
  const page = readFileSync(join(FRONTEND_DIR, 'src', 'pages', 'PointsLedger.vue'), 'utf8')
  const declared = [...page.matchAll(/value: '([A-Z_]+)'/g)].map((m) => m[1])
  const backend = collectGoSource(BACKEND_INTERNAL)

  it('✓ 至少声明了回收核验与兑换两类', () => {
    expect(declared).toContain('RECYCLE_VERIFY')
    expect(declared).toContain('EXCHANGE')
  })

  it('✓ 每个筛选值都在后端代码中真实出现（不存在幽灵来源）', () => {
    expect(declared.length).toBeGreaterThan(0)
    const ghosts = declared.filter((v) => !backend.includes(`"${v}"`))
    expect(ghosts, `以下筛选值后端从未写入：\n${ghosts.join('\n')}`).toEqual([])
  })
})
