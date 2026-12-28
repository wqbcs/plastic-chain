/**
 * UserProfile.contract.test.js - 个人页统计口径
 *
 * 实拍发现的缺陷：「累计投放(次)」这一格绑的是 stats.total_recycled（总重量 kg），
 * 于是页面出现「2.5 次」这种小数次数。次数只能来自 total_recycled_count。
 */
import { describe, it, expect } from 'vitest'
import fs from 'node:fs'
import path from 'node:path'

const SFC = path.resolve(__dirname, '../pages/UserProfile/UserProfile.vue')
const src = fs.readFileSync(SFC, 'utf8')
const tpl = src.slice(0, src.indexOf('<script'))

describe('UserProfile · 统计口径', () => {
  it('「累计投放(次)」插值的是次数，不是重量', () => {
    expect(tpl).toMatch(/\{\{\s*stats\.recycled_count\s*\}\}/)
    expect(tpl).not.toMatch(/\{\{\s*stats\.total_recycled\s*\}\}/)
  })

  it('两次字段都在 stats 里初始化，避免模板读到 undefined', () => {
    expect(src).toMatch(/recycled_count: 0/)
    expect(src).toMatch(/total_recycled: 0/)
  })

  it('recycled_count 取自 total_recycled_count', () => {
    expect(src).toMatch(/recycled_count: Number\(meUser\.total_recycled_count\) \|\| 0/)
  })
})
