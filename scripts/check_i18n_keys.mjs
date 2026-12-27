#!/usr/bin/env node
/**
 * i18n 缺键门禁（P1-04）
 *
 * 检查两件事（只检测、只报错，绝不触碰 fallback 行为）：
 *   A. 代码引用缺键：src 中 t('...')/$t('...') 引用的键必须在【每种语言】都存在。
 *      测试文件（*.test.*、tests/）被排除——负空间用例（如 i18n.test.js 故意
 *      探测 fallback 的 'nonexistent.key'）是特性不是缺陷。
 *   B. 语言间平整：任一语言里存在的键，必须所有语言都有（防「英文有中文没有」）。
 *
 * 存量处理：scripts/i18n_missing_baseline.json 记录已批准的存量缺键（带日期与理由）。
 * 棘轮语义：出现基线之外的新缺键 → exit 1；基线内的键被补齐 → 通过并提示
 * 可收敛基线（--update-baseline 重新生成）。缺键只减不增。
 *
 * 用法：
 *   node scripts/check_i18n_keys.mjs              # 门禁模式（CI）
 *   node scripts/check_i18n_keys.mjs --update-baseline   # 收敛基线（人工触发）
 */
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const SRC_DIR = path.join(ROOT, 'frontend-mini-program', 'src')
const I18N_FILE = path.join(SRC_DIR, 'locale', 'i18n.js')
const BASELINE_FILE = path.join(ROOT, 'scripts', 'i18n_missing_baseline.json')

/* ---------- 1. 提取词条键（词条已拆到 locale/messages/<code>.js，
   每个文件都是 `export default { ... }` 纯数据；
   用 Function 求值只截取数据段，不执行任何逻辑代码，
   这样门禁不依赖运行时、也不需要把 ESM 词典打进 node 模块图。） ---------- */
const MESSAGES_DIR = path.join(SRC_DIR, 'locale', 'messages')

function loadTranslations() {
  if (!fs.existsSync(MESSAGES_DIR)) {
    // 兼容旧结构（词条曾内联在 i18n.js 的 translations 字面量里）
    const src = fs.readFileSync(I18N_FILE, 'utf8')
    const start = src.indexOf('const translations')
    const end = src.indexOf('const STORAGE_KEY')
    if (start < 0 || end < 0 || end <= start) {
      throw new Error('无法定位词条数据段（i18n.js 与 locale/messages 都没有？）')
    }
    const seg = src.slice(start, end).replace('const translations =', 'module.exports =')
    const m = { exports: {} }
    new Function('module', 'exports', seg)(m, m.exports)
    return m.exports
  }
  const out = {}
  for (const name of fs.readdirSync(MESSAGES_DIR)) {
    if (!name.endsWith('.js')) continue
    const code = name.replace(/\.js$/, '')
    const src = fs.readFileSync(path.join(MESSAGES_DIR, name), 'utf8')
    const start = src.indexOf('export default')
    if (start < 0) throw new Error(`locale/messages/${name} 里找不到 export default`)
    const seg = src.slice(start).replace('export default', 'module.exports =')
    const m = { exports: {} }
    new Function('module', 'exports', seg)(m, m.exports)
    out[code] = m.exports
  }
  return out
}

function walkKeys(obj, prefix = '') {
  return Object.entries(obj).flatMap(([k, v]) =>
    v && typeof v === 'object' ? walkKeys(v, prefix + k + '.') : [prefix + k],
  )
}

/* ---------- 2. 提取代码引用键（排除测试文件） ---------- */
const KEY_RE = /[$]?\bt\(\s*['"`]([A-Za-z0-9_.]+)['"`]/g
const SKIP_RE = /(\.test\.|\.spec\.|[\\/]tests?[\\/])/

function collectUsedKeys(dir, out = new Set()) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      if (entry.name === 'node_modules' || entry.name.startsWith('.')) continue
      collectUsedKeys(full, out)
    } else if (/\.(vue|js|ts)$/.test(entry.name) && !SKIP_RE.test(full)) {
      const content = fs.readFileSync(full, 'utf8')
      for (const m of content.matchAll(KEY_RE)) out.add(m[1])
    }
  }
  return out
}

/* ---------- 3. 主流程 ---------- */
const translations = loadTranslations()
const locales = Object.keys(translations)
if (locales.length === 0) {
  console.error('i18n.js 未导出任何语言词条')
  process.exit(1)
}
const keySets = Object.fromEntries(locales.map((l) => [l, new Set(walkKeys(translations[l]))]))
const allKeys = new Set(locales.flatMap((l) => [...keySets[l]]))
const usedKeys = collectUsedKeys(SRC_DIR)

// A. 代码引用缺键（任一语言缺失即计入，报告到具体语言）
const missingUsed = []
for (const key of usedKeys) {
  const missingIn = locales.filter((l) => !keySets[l].has(key))
  if (missingIn.length > 0) missingUsed.push({ key, missingIn })
}
// B. 语言间不平（含未被代码引用的键）
const parityGaps = []
for (const key of allKeys) {
  const missingIn = locales.filter((l) => !keySets[l].has(key))
  if (missingIn.length > 0) parityGaps.push({ key, missingIn })
}

const gapKey = (g) => `${g.key}@${[...g.missingIn].sort().join(',')}`
const current = new Map([...missingUsed, ...parityGaps].map((g) => [gapKey(g), g]))

/* ---------- 4. 基线比对 ---------- */
const updateMode = process.argv.includes('--update-baseline')
if (updateMode) {
  const baseline = {
    _meta: {
      purpose: 'i18n 存量缺键棘轮基线（只减不增）。修复缺键后用 --update-baseline 收敛本文件。',
      updated_at: new Date().toISOString().slice(0, 10),
      rule: '出现在代码引用或任一语言缺失、且不在本清单内的键 → 门禁失败',
    },
    missing: [...current.values()].map((g) => ({ key: g.key, missing_in: [...g.missingIn].sort() })),
  }
  fs.writeFileSync(BASELINE_FILE, JSON.stringify(baseline, null, 2) + '\n')
  console.log(`baseline 已更新：${baseline.missing.length} 条存量缺键`)
  process.exit(0)
}

const baseline = JSON.parse(fs.readFileSync(BASELINE_FILE, 'utf8'))
const baselineKeys = new Set(baseline.missing.map((g) => `${g.key}@${g.missing_in.join(',')}`))

const newGaps = [...current.values()].filter((g) => !baselineKeys.has(gapKey(g)))
const fixedGaps = baseline.missing.filter((g) => !current.has(`${g.key}@${g.missing_in.join(',')}`))

console.log(`语言: ${locales.join(', ')}；词条总键数(并集): ${allKeys.size}；代码引用键: ${usedKeys.size}`)
console.log(`当前缺键(并集口径): ${current.size}；基线存量: ${baseline.missing.length}`)

if (fixedGaps.length > 0) {
  console.log(`✔ 自基线以来已补齐 ${fixedGaps.length} 条（可运行 --update-baseline 收敛基线）:`)
  for (const g of fixedGaps) console.log(`    - ${g.key} @${g.missing_in.join(',')}`)
}

if (newGaps.length > 0) {
  console.error(`✘ 发现基线外新增缺键 ${newGaps.length} 条（缺键只减不增）:`)
  for (const g of newGaps) console.error(`    - ${g.key} 缺失于: ${g.missingIn.join(', ')}`)
  process.exit(1)
}
console.log('✔ 无缺键新增（基线内存量不阻断，修复请见基线文件注释）')
