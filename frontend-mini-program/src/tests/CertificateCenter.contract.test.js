/**
 * CertificateCenter.contract.test.js - 证书中心统计卡契约
 *
 * 为什么用源码契约而不是挂载：这个 SFC 在 vitest 的模板编译阶段就会挂
 * （Codegen node is missing，van 组件未注册时的编译器老问题），挂载式测试
 * 跑不起来。而被测的东西本身就是一个模板写法错误，直接钉源码最稳。
 *
 * 实拍发现的缺陷：第三张卡「团队证书」写成 `teams.length`，而 teams 是
 * computed 出来的**数字**，对数字取 .length 恒为 undefined —— 网页上那一格
 * 永远是空白，看着像少了个数据。
 */
import { describe, it, expect } from 'vitest'
import fs from 'node:fs'
import path from 'node:path'

const SFC = path.resolve(__dirname, '../pages/CertificateCenter/CertificateCenter.vue')
const src = fs.readFileSync(SFC, 'utf8')
// 只看模板区：注释里会复述这个历史缺陷（`teams.length`），全文匹配会自己撞自己。
// 边界取 <script，不能取第一个 </template> —— 页面里还有若干 <template #slot>。
const tpl = src.slice(0, src.indexOf('<script'))

describe('CertificateCenter · 统计卡', () => {
  it('团队证书卡插值的是数字本身，不是数组的 length', () => {
    expect(tpl).toMatch(/\{\{\s*teamCertCount\s*\}\}/)
    expect(tpl).not.toMatch(/teams\.length/)
  })

  it('teamCertCount 是按 subject_type 过滤出的张数', () => {
    expect(src).toMatch(/const teamCertCount = computed\(\(\) => certificates\.value\.filter\(c => c\.subject_type === 'TEAM'\)\.length\)/)
  })

  it('三张统计卡都只有一个数字插值位', () => {
    const cards = tpl.split('class="stat-card"').slice(1)
    expect(cards).toHaveLength(3)
    for (const card of cards) {
      expect(card).toMatch(/\{\{[^}]+\}\}/)
    }
  })

  it('累计减碳取快照最大值，不做证书求和', () => {
    // 证书载的是签发那一刻的累计值，求和等于把同一份减碳数两遍。
    expect(src).toMatch(/Math\.max\(max, Number\(c\.carbon_kg\) \|\| 0\)/)
    expect(src).not.toMatch(/reduce\(\(sum, c\) => sum \+ c\.carbon_kg/)
  })
})
