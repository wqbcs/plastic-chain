/**
 * pointsLedgerFilters.test.js
 *
 * 积分流水的筛选器必须与后端的来源清单完全一致：后端按精确匹配过滤，
 * 写错一个字母或沿用已废弃的类型，用户选中后只会看到空列表。
 *
 * 单一事实来源是 backend/internal/domain/points/sources.go 的常量清单；
 * 这里直接解析该文件，要求前端筛选器与常量集合「双向相等」：
 *   - 前端不能出现后端没有的来源（幽灵筛选项）；
 *   - 后端新增来源时必须同步前端（否则用户筛不到该类流水）。
 */
import { describe, it, expect } from 'vitest'
import { readFileSync, existsSync } from 'node:fs'
import { join } from 'node:path'

const FRONTEND_DIR = process.cwd()
const SOURCES_GO = join(FRONTEND_DIR, '..', 'backend', 'internal', 'domain', 'points', 'sources.go')

function backendSources() {
  if (!existsSync(SOURCES_GO)) return []
  const src = readFileSync(SOURCES_GO, 'utf8')
  return [...src.matchAll(/\bSource\w+\s*=\s*"([A-Z_]+)"/g)].map((m) => m[1])
}

describe('积分流水筛选器与后端 source_type 对齐', () => {
  const page = readFileSync(join(FRONTEND_DIR, 'src', 'pages', 'PointsLedger.vue'), 'utf8')
  // 只取筛选器选项（<picker> 里的 value 字面量），避免把其它字符串算进来。
  const declared = [...page.matchAll(/value: '([A-Z_]+)'/g)].map((m) => m[1])
  const backend = backendSources()

  it('✓ 后端来源常量可读取（guard 不空转）', () => {
    expect(backend.length).toBeGreaterThan(0)
  })

  it('✓ 前端筛选值都是后端真实来源（不存在幽灵来源）', () => {
    const ghosts = declared.filter((v) => !backend.includes(v))
    expect(ghosts, `以下筛选值不在 sources.go 中：\n${ghosts.join('\n')}`).toEqual([])
  })

  it('✓ 后端每个来源都有对应筛选项（新增来源必须同步前端）', () => {
    const missing = backend.filter((v) => !declared.includes(v))
    expect(missing, `以下来源缺少筛选项：\n${missing.join('\n')}`).toEqual([])
  })
})
