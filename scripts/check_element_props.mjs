#!/usr/bin/env node
/**
 * 门禁：Element Plus 组件上的属性名必须真是该组件的 prop。
 *
 * 为什么需要它（与 check_vant_props.mjs 同源）：
 *   2026-12-27 在 C 端查「商城永远 4 列」，根因是模板写错 prop 名
 *   （`:column-count` 应为 `:column-num`）。写错的属性在 Vue 里不会报错 ——
 *   它原样落到 DOM attribute 上被忽略，组件退回默认值，页面看着正常但没有效果。
 *   后台同样有这类坑：Element Plus 2.x 移除过一批旧 prop（如 `size="medium"`、
 *   `<el-table :border>` 之外的 Vant 式写法），靠人眼 review 抓不住。
 *
 * 做法：
 *   1. 扫 frontend-mini-component/src 下的 .vue 模板，抽出 `<el-xxx ...>` 的属性；
 *   2. import('element-plus/es/components/<dir>/index.mjs') 找到对应组件导出，
 *      读真实 props 键（不维护人肉名单，升级自动跟随）；
 *   3. 属性名（kebab / camel、`:x` 绑定）不在 props 里就判红。
 *
 * 目录解析：`el-table-column` 在 components/table（没有 table-column 目录），
 * 所以按「整名 → 逐段回退」的顺序找导出：el-table-column → table-column ✗ → table ✓。
 *
 * 用法：
 *   node scripts/check_element_props.mjs
 *   node scripts/check_element_props.mjs --selftest
 */
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

const HERE = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(HERE, '..')
const APP = path.join(ROOT, 'frontend-mini-component')
const SRC = path.join(APP, 'src')
const EP = path.join(APP, 'node_modules', 'element-plus', 'es', 'components')

const GENERIC_ATTRS = new Set([
  'class', 'style', 'id', 'role', 'tabindex', 'title', 'lang', 'dir', 'hidden',
  'key', 'ref', 'is', 'slot', 'part', 'draggable', 'contenteditable',
])
const GENERIC_PREFIXES = ['aria-', 'data-', 'on']

function propCandidates(attr) {
  const raw = attr.replace(/^[:@]/, '').replace(/^v-bind:/, '')
  const kebab = raw.replace(/([a-z0-9])([A-Z])/g, '$1-$2').toLowerCase()
  const camel = kebab.replace(/-([a-z0-9])/g, (_, c) => c.toUpperCase())
  return [raw, kebab, camel]
}

function isIgnoredAttr(attr) {
  if (!attr) return true
  if (attr.startsWith('@') || attr.startsWith('#') || attr.startsWith('v-')) return true
  const bare = attr.replace(/^[:@]/, '').toLowerCase()
  if (!bare) return true
  if (GENERIC_ATTRS.has(bare)) return true
  return GENERIC_PREFIXES.some((p) => bare.startsWith(p))
}

function sliceTags(source, tagName) {
  const out = []
  const openRe = new RegExp(`<${tagName}(?=[\\s/>])`, 'g')
  let m
  while ((m = openRe.exec(source))) {
    let i = m.index + m[0].length
    let quote = null
    for (; i < source.length; i++) {
      const ch = source[i]
      if (quote) { if (ch === quote) quote = null; continue }
      if (ch === '"' || ch === "'") { quote = ch; continue }
      if (ch === '>') break
    }
    out.push({ attrText: source.slice(m.index + m[0].length, i), line: source.slice(0, m.index).split('\n').length })
  }
  return out
}

function attrNames(attrText) {
  const names = []
  let i = 0
  while (i < attrText.length) {
    const ch = attrText[i]
    if (/\s|\//.test(ch)) { i++; continue }
    let j = i
    while (j < attrText.length && !/[\s=/>]/.test(attrText[j])) j++
    names.push(attrText.slice(i, j))
    i = j
    while (i < attrText.length && /\s/.test(attrText[i])) i++
    if (attrText[i] === '=') {
      i++
      while (i < attrText.length && /\s/.test(attrText[i])) i++
      const q = attrText[i]
      if (q === '"' || q === "'") {
        i++
        while (i < attrText.length && attrText[i] !== q) i++
        i++
      } else {
        while (i < attrText.length && !/[\s>]/.test(attrText[i])) i++
      }
    }
  }
  return names
}

const cache = new Map()
let exportIndex = null

/**
 * 一次性把 element-plus/es/components/* 的导出名 → props 建成索引。
 *
 * 为什么不用「按目录名猜」：EP 的子组件散落在父目录里 —— `el-option` 在
 * components/select、`el-aside`/`el-header` 在 components/container，
 * 目录名和标签名对不上。逐个 import 一遍（约 90 个模块）能得到真实导出表，
 * 比维护一张映射表更抗升级。
 */
async function buildExportIndex() {
  const map = new Map()
  for (const entry of fs.readdirSync(EP, { withFileTypes: true })) {
    if (!entry.isDirectory()) continue
    const file = path.join(EP, entry.name, 'index.mjs')
    if (!fs.existsSync(file)) continue
    try {
      const mod = await import(pathToFileURL(file).href)
      for (const [name, comp] of Object.entries(mod)) {
        if (!name.startsWith('El')) continue
        const props = comp && comp.props ? Object.keys(comp.props) : []
        map.set(name, { props, dir: entry.name })
      }
    } catch {
      /* 个别模块导入失败不影响其它组件；真用到时会报「无法核验」 */
    }
  }
  return map
}

async function propsOf(kebab) {
  if (cache.has(kebab)) return cache.get(kebab)
  if (!exportIndex) exportIndex = await buildExportIndex()
  const exportName = 'El' + kebab.replace(/^el-/, '').split('-').map((s) => s[0].toUpperCase() + s.slice(1)).join('')
  const found = exportIndex.get(exportName)
  // 无 props 的组件（纯插槽容器）没得核，跳过而不是判红。
  const result = !found
    ? { error: `element-plus/es/components 里没有导出 ${exportName}` }
    : found.props.length
      ? { props: found.props, dir: found.dir }
      : { skip: true, dir: found.dir }
  cache.set(kebab, result)
  return result
}

async function lintSource(source, fileLabel) {
  const problems = []
  const tagRe = /<(el-[a-z0-9-]+)/g
  const tags = new Set()
  let m
  while ((m = tagRe.exec(source))) tags.add(m[1])

  for (const tag of tags) {
    const info = await propsOf(tag)
    if (info.skip) continue
    if (info.error) {
      problems.push({ file: fileLabel, line: 0, msg: `<${tag}> 无法核验：${info.error}` })
      continue
    }
    const allowed = new Set(info.props)
    for (const tagBlock of sliceTags(source, tag)) {
      for (const attr of attrNames(tagBlock.attrText)) {
        if (isIgnoredAttr(attr)) continue
        if (attr.startsWith('v-bind=') || attr === 'v-bind') continue
        const cands = propCandidates(attr)
        if (cands.some((c) => allowed.has(c))) continue
        problems.push({
          file: fileLabel,
          line: tagBlock.line,
          msg: `<${tag}> 上没有属性「${attr}」——不是 prop，会被静默忽略`,
        })
      }
    }
  }
  return problems
}

function walkVue(dir, acc = []) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const p = path.join(dir, entry.name)
    if (entry.isDirectory()) walkVue(p, acc)
    else if (entry.name.endsWith('.vue')) acc.push(p)
  }
  return acc
}

function templateOf(source) {
  const m = source.match(/<template>([\s\S]*?)<\/template>/)
  return m ? m[1] : source
}

async function selftest() {
  const cases = [
    {
      name: '正确写法（el-table 的 :data、el-table-column 的 prop/label）应通过',
      src: `<template><el-table :data="rows"><el-table-column prop="id" label="ID" /></el-table></template>`,
      expectProblems: 0,
    },
    {
      name: 'el-table 上写 Vant 式的 max-height 短线也通过（kebab→camel）',
      src: `<template><el-table :data="rows" max-height="400" stripe /></el-table></template>`,
      expectProblems: 0,
    },
    {
      name: '写错 prop（el-table 的 column-count）应判红',
      src: `<template><el-table :data="rows" :column-count="3" /></template>`,
      expectProblems: 1,
    },
    {
      name: '事件/插槽/指令/:class/:style/:key/aria 都不算错',
      src: `<template><el-dialog v-model="v" class="x" :style="{width:'80%'}" aria-label="弹窗" @close="onClose"><template #footer><span :key="1" /></template></el-dialog></template>`,
      expectProblems: 0,
    },
    {
      name: '子组件目录回退（el-table-column 在 components/table）能解析',
      src: `<template><el-table-column /></template>`,
      expectProblems: 0,
    },
  ]
  let failed = 0
  for (const c of cases) {
    const problems = await lintSource(templateOf(c.src), c.name)
    const ok = problems.length === c.expectProblems
    console.log(`${ok ? 'PASS' : 'FAIL'}  自证：${c.name}（期望 ${c.expectProblems}，实际 ${problems.length}）`)
    if (!ok) {
      failed++
      for (const p of problems) console.log(`      ${p.msg}`)
    }
  }
  if (failed) {
    console.error(`\n自证失败 ${failed} 条：门禁逻辑本身不可信`)
    process.exit(1)
  }
  console.log('\n自证全部通过。')
}

async function main() {
  if (process.argv.includes('--selftest')) return selftest()
  if (!fs.existsSync(EP)) {
    console.error(`找不到 ${EP}，请先在 frontend-mini-component 下安装依赖`)
    process.exit(1)
  }
  const files = walkVue(SRC)
  const all = []
  for (const file of files) {
    const problems = await lintSource(templateOf(fs.readFileSync(file, 'utf8')), path.relative(ROOT, file).replace(/\\/g, '/'))
    all.push(...problems)
  }
  if (!all.length) {
    console.log(`PASS  ${files.length} 个 .vue 的 el-* 属性名都与 Element Plus props 一致`)
    return
  }
  console.error(`FAIL  发现 ${all.length} 处 el-* 属性名不是该组件的 prop（会被静默忽略）\n`)
  for (const p of all) console.error(`  ${p.file}:${p.line}  ${p.msg}`)
  process.exit(1)
}

main().catch((e) => {
  console.error('门禁自身异常：', e)
  process.exit(1)
})
