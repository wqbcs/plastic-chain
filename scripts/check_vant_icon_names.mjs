#!/usr/bin/env node
/**
 * Vant 图标名门禁：`<van-icon name="...">` 里的名字必须是图标字体里真实存在的类。
 *
 * 为什么需要这条门禁：写错图标名是「静默坏」的最典型形态 —— 不报错、不告警、
 * 不画占位方块，就是这一块什么都没有。设计师看不出来，review 也看不出来，
 * 只有把页面真的渲染出来才可能发现（而且往往是靠卡片高度对不齐才发现的）。
 *
 * 实拍证据：核验员工作台第三张卡写的是 list-o（Vant 没有这个图标），
 * 页面渲染出来卡片顶部直接塌了一块，其余三张都有图标。
 *
 * 判定：
 *   1) 从 vant 包的样式里收集全部 `van-icon-<name>:before` 得出合法名单；
 *   2) 扫两个前端 src 下所有 `<van-icon ...>` 标签的静态 name="x"（跳过 :name 绑定）；
 *   3) 有任何一个不在名单里 → 失败并列出文件与行号。
 *
 * 用法：node scripts/check_vant_icon_names.mjs
 */
import { existsSync, readFileSync, readdirSync } from 'node:fs'
import { join, relative, resolve } from 'node:path'

const ROOT = resolve(process.cwd())
const APPS = ['frontend-mini-program', 'frontend-mini-component']
const SKIP_DIRS = new Set(['node_modules', 'dist', 'dist-perf', '.git', 'coverage', '.vite'])

/** 从某个 app 的 vant 包里收集合法图标名 */
function collectKnownIcons(app) {
  const base = join(ROOT, app, 'node_modules/vant/es')
  if (!existsSync(base)) return null
  const known = new Set()
  const walk = (dir) => {
    for (const e of readdirSync(dir, { withFileTypes: true })) {
      const p = join(dir, e.name)
      if (e.isDirectory()) walk(p)
      else if (e.name.endsWith('.css')) {
        const css = readFileSync(p, 'utf8')
        for (const m of css.matchAll(/\.van-icon-([a-z0-9-]+):before/g)) known.add(m[1])
      }
    }
  }
  walk(base)
  return known.size ? known : null
}

/** 扫 src 下所有 <van-icon> 标签里的静态 name */
function scanUsages(app) {
  const dir = join(ROOT, app, 'src')
  const hits = []
  if (!existsSync(dir)) return hits
  const walk = (d) => {
    for (const e of readdirSync(d, { withFileTypes: true })) {
      if (SKIP_DIRS.has(e.name)) continue
      const p = join(d, e.name)
      if (e.isDirectory()) { walk(p); continue }
      if (!/\.(vue|js|ts)$/.test(e.name)) continue
      const src = readFileSync(p, 'utf8')
      // 只认 <van-icon ...> 标签内部，避免把 <van-tab name="carbon">、
      // <input name="a11y-profile">、<slot name="actions"> 这类同名属性误判。
      for (const tag of src.matchAll(/<van-icon\b[^>]*>/g)) {
        const tagText = tag[0]
        for (const attr of tagText.matchAll(/(^|\s):?name="([^"]*)"/g)) {
          const raw = attr[2]
          if (attr[0].includes(':name')) continue // 动态绑定交给运行时，静态检查管不了
          // 支持 name="a b" 这种多图标写法（vant 允许），逐个校验
          for (const name of raw.split(/\s+/).filter(Boolean)) {
            const lineNo = src.slice(0, tag.index).split('\n').length
            hits.push({ file: relative(ROOT, p).replace(/\\/g, '/'), line: lineNo, name })
          }
        }
      }
    }
  }
  walk(dir)
  return hits
}

let total = 0
const bad = []
for (const app of APPS) {
  const known = collectKnownIcons(app)
  if (!known) continue
  const hits = scanUsages(app)
  total += hits.length
  for (const h of hits) {
    if (!known.has(h.name)) bad.push(h)
  }
}

const unique = new Map()
for (const b of bad) {
  const key = `${b.name}|${b.file}`
  if (!unique.has(key)) unique.set(key, b)
}

if (unique.size === 0) {
  console.log(`✓ Vant 图标名门禁通过：${total} 处静态用法全部命中图标字体`)
  process.exit(0)
}
console.error(`✗ 有 ${unique.size} 处图标名在 Vant 图标字体里不存在（页面会静默空白）：`)
for (const b of unique.values()) {
  console.error(`  - ${b.name}  ${b.file}:${b.line}`)
}
console.error('\n修法：换成真实存在的图标名。可用名单见 node_modules/vant/es 下任意 *.css 的 .van-icon-<name>:before。')
process.exit(1)
