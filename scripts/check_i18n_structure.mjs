#!/usr/bin/env node
// 词条结构门禁：locale/messages/<code>.js 里出现重复的模块名或重复的词条键时直接失败。
//
// 为什么需要这条：JS 对象字面量允许重复键，后者静默覆盖前者。被覆盖的键不会报错、
// 也不会被 check_i18n_keys 的「并集口径」发现（并集是解析后的对象，早就丢了），
// 前端只会把裸键名渲染到界面上。2026-12 就因为一份被复制两份的 login/gamification/trace 块，
// 让登录失败提示与扫码取消提示长期显示英文键名。
//
// 检查项：
//   1. 同一文件内重复的顶层模块（如两个 trace: { ... }）
//   2. 同一对象内重复的键（含嵌套对象，如 mall: { orders: {...}, orders: {...} }）
//   3. 四个语种的顶层模块清单必须完全一致
import { readFileSync, readdirSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const HERE = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(HERE, '..')
const DIR = path.join(ROOT, 'frontend-mini-program', 'src', 'locale', 'messages')

/** 去掉行内字符串，避免字符串里的 { } , 干扰结构扫描 */
function stripStrings(line) {
  let out = ''
  let inS = null
  for (let i = 0; i < line.length; i++) {
    const c = line[i]
    if (inS) {
      if (c === '\\') i++
      else if (c === inS) inS = null
      out += ' '
      continue
    }
    if (c === "'" || c === '"' || c === '`') {
      inS = c
      out += ' '
      continue
    }
    out += c
  }
  return out
}

/** 扫描一个文件的「栈式」结构：每层对象记录出现过的键 */
function scan(file) {
  const lines = readFileSync(file, 'utf8').split(/\r?\n/)
  const problems = []
  const stack = [{ keys: new Map(), name: '(root)' }]
  const topModules = []
  for (let i = 0; i < lines.length; i++) {
    const src = lines[i]
    const code = stripStrings(src)
    const kv = code.match(/^(\s*)([A-Za-z0-9_]+)\s*:\s*\{/)
    if (kv) {
      const depth = stack.length
      const frame = stack[depth - 1]
      const key = kv[2]
      const label = depth === 1 ? key : `${frame.name}.${key}`
      if (frame.keys.has(key)) {
        problems.push(`重复键 ${label}（第 ${frame.keys.get(key)} 行与第 ${i + 1} 行）`)
      } else {
        frame.keys.set(key, i + 1)
      }
      if (depth === 1) topModules.push(key)
      stack.push({ keys: new Map(), name: label })
      continue
    }
    // 叶子键：key: value 或 key: value,
    const leaf = code.match(/^(\s*)([A-Za-z0-9_]+)\s*:/)
    if (leaf && stack.length > 1) {
      const frame = stack[stack.length - 1]
      const key = leaf[2]
      if (frame.keys.has(key)) {
        problems.push(`重复键 ${frame.name}.${key}（第 ${frame.keys.get(key)} 行与第 ${i + 1} 行）`)
      } else {
        frame.keys.set(key, i + 1)
      }
    }
    const closes = (code.match(/\}/g) || []).length
    for (let c = 0; c < closes && stack.length > 1; c++) stack.pop()
  }
  return { problems, topModules }
}

if (!readdirSync(DIR).length) {
  console.error(`✘ 找不到词条目录：${DIR}`)
  process.exit(1)
}

const modulesByLocale = new Map()
let failed = 0
for (const name of readdirSync(DIR).sort()) {
  if (!name.endsWith('.js')) continue
  const code = name.replace(/\.js$/, '')
  const { problems, topModules } = scan(path.join(DIR, name))
  modulesByLocale.set(code, topModules)
  if (problems.length) {
    failed++
    console.error(`✘ ${name}`)
    for (const p of problems) console.error(`    - ${p}`)
  } else {
    console.log(`✓ ${name}：${topModules.length} 个顶层模块，无重复键`)
  }
}

const ref = [...modulesByLocale.keys()][0]
const refSet = modulesByLocale.get(ref) || []
for (const [code, list] of modulesByLocale) {
  const missing = refSet.filter((k) => !list.includes(k))
  const extra = list.filter((k) => !refSet.includes(k))
  if (missing.length || extra.length) {
    failed++
    console.error(`✘ ${code} 与 ${ref} 的顶层模块清单不一致`)
    if (missing.length) console.error(`    缺少：${missing.join(', ')}`)
    if (extra.length) console.error(`    多出：${extra.join(', ')}`)
  }
}

if (failed) {
  console.error(`\n✘ 词条结构门禁未通过（${failed} 个文件）`)
  process.exit(1)
}
console.log('\n✓ 词条结构门禁通过：无重复模块、无重复键、四语顶层模块一致')
