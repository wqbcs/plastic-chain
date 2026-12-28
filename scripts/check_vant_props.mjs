#!/usr/bin/env node
/**
 * 门禁：Vant 组件上的属性名必须真是该组件的 prop。
 *
 * 为什么需要它：
 *   2026-12-27 商城页排查「商品卡挤成 4 列、按钮折成两行」时，根因是模板里写着
 *   `:column-count="isIOS ? 2 : 3"`，而 Vant 4 的 Grid 列数 prop 叫 `column-num`
 *   （node_modules/vant/es/grid/Grid.mjs: columnNum: makeNumericProp(4)）。
 *   属性名写错时 Vue 不会报错 —— 它原样落到 DOM attribute 上被忽略，组件退回默认值。
 *   于是「iOS 两列、其它三列」这个适配从来没生效过，所有设备都排 4 列。
 *
 *   这类 bug 的共同形态是「代码看起来做了适配，实际一个字符都没起作用」，
 *   静态检查能一眼抓住，跑测试却抓不到（渲染不报错）。同理还有 `gap="15px"`
 *   写在 van-grid 上（Vant 栅格间距的 prop 是 gutter）。
 *
 * 做法：
 *   1. 扫 src 下所有 .vue 的模板部分，抽出 `<van-xxx ...>` 标签上的属性；
 *   2. 用 `import('vant/es/<dir>/index.mjs')` 读该组件真实的 props 键
 *      （不靠人肉维护名单，Vant 升级后自动跟着变）；
 *   3. 属性名（kebab 或 camel、带不带 `:` 绑定都算）不在 props 里就判红。
 *
 * 刻意放过的：
 *   - 事件（`@click` / `v-on:`）、插槽（`#default`）、指令（`v-if` / `v-show` …）
 *   - 通用 DOM 属性与无障碍属性（class/style/id/role/tabindex，aria- 与 data- 前缀）
 *   - `key` / `ref` / `is`
 *   - 带 `v-bind="obj"` 展开的标签：属性名在运行时才知道，静态检查无从判断
 *
 * 用法：
 *   node scripts/check_vant_props.mjs            # 检查
 *   node scripts/check_vant_props.mjs --selftest # 自证门禁本身有效
 */
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

const HERE = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(HERE, '..')
const APP = path.join(ROOT, 'frontend-mini-program')
const SRC = path.join(APP, 'src')
const VANT_ES = path.join(APP, 'node_modules', 'vant', 'es')

// 通用 DOM / 无障碍属性：出现在 van- 标签上也合法（Vue 会透传到根元素）。
const GENERIC_ATTRS = new Set([
  'class', 'style', 'id', 'role', 'tabindex', 'title', 'lang', 'dir', 'hidden',
  'key', 'ref', 'is', 'slot', 'name', 'part', 'exportparts', 'draggable',
  'contenteditable', 'spellcheck', 'translate', 'autofocus', 'nonce',
])
const GENERIC_PREFIXES = ['aria-', 'data-', 'on']

/** 属性名归一：'column-num' / 'columnNum' / ':column-count' → 小驼峰候选集 */
function propCandidates(attr) {
  const raw = attr.replace(/^[:@]/, '').replace(/^v-bind:/, '')
  const kebab = raw.replace(/([a-z0-9])([A-Z])/g, '$1-$2').toLowerCase()
  const camel = kebab.replace(/-([a-z0-9])/g, (_, c) => c.toUpperCase())
  return [raw, kebab, camel]
}

function isIgnoredAttr(attr) {
  if (!attr) return true
  if (attr.startsWith('@') || attr.startsWith('#') || attr.startsWith('v-')) return true
  // `:class` / `:style` / `:key` / `:aria-label` 这类带绑定的通用属性：
  // 去掉前缀再判，否则会把最常写的一批写法当成误报。
  const bare = attr.replace(/^[:@]/, '').toLowerCase()
  if (!bare) return true
  if (GENERIC_ATTRS.has(bare)) return true
  return GENERIC_PREFIXES.some((p) => bare.startsWith(p))
}

/** 把模板里 <van-x ...> 的标签块切出来（粗糙但足够：按 ">" 且不在引号内判断） */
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
    const inner = source.slice(m.index + m[0].length, i)
    out.push({ attrText: inner, line: source.slice(0, m.index).split('\n').length })
  }
  return out
}

/** 从标签属性串里抽属性名（跳过引号内的值） */
function attrNames(attrText) {
  const names = []
  let i = 0
  while (i < attrText.length) {
    const ch = attrText[i]
    if (/\s|\//.test(ch)) { i++; continue }
    // 读一个属性名：允许 : @ # . v- 前缀与冒号点号
    let j = i
    while (j < attrText.length && !/[\s=/>]/.test(attrText[j])) j++
    const name = attrText.slice(i, j)
    names.push(name)
    i = j
    // 跳过分隔符与值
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

/** 组件 kebab 名 → vant/es 下的模块路径与导出名 */
function vantModule(kebab) {
  const parts = kebab.split('-')
  const dir = kebab
  const exportName = parts.map((p) => p[0].toUpperCase() + p.slice(1)).join('')
  return { dir, exportName }
}

const propCache = new Map()
async function propsOf(kebab) {
  if (propCache.has(kebab)) return propCache.get(kebab)
  const { dir, exportName } = vantModule(kebab)
  const entry = path.join(VANT_ES, dir, 'index.mjs')
  let result
  if (!fs.existsSync(entry)) {
    result = { error: `node_modules/vant/es/${dir}/index.mjs 不存在` }
  } else {
    try {
      const mod = await import(pathToFileURL(entry).href)
      const comp = mod[exportName] || mod.default
      const props = comp && comp.props ? Object.keys(comp.props) : null
      // 无 props 的组件（如 SwipeItem 只有插槽）没得核，跳过而不是判红：
      // 门禁的职责是「属性名写错」，不是「组件必须有 prop」。
      result = props && props.length ? { props } : { skip: true }
    } catch (e) {
      result = { error: `import 失败：${e.message}` }
    }
  }
  propCache.set(kebab, result)
  return result
}

/** 检查一段源码，返回问题列表（供 --selftest 复用同一套逻辑） */
async function lintSource(source, fileLabel) {
  const problems = []
  const tagRe = /<(van-[a-z0-9-]+)/g
  const tags = new Set()
  let m
  while ((m = tagRe.exec(source))) tags.add(m[1])

  for (const tag of tags) {
    const kebab = tag.slice(4)
    const info = await propsOf(kebab)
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
          msg: `<${tag}> 上没有属性「${attr}」——不是 prop，会被静默忽略（可用：${info.props.join(', ')}）`,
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
      name: '正确的列数 prop（column-num）应通过',
      src: `<template><van-grid :column-num="2" :gutter="10"><van-grid-item /></van-grid></template>`,
      expectProblems: 0,
    },
    {
      name: '写错成 column-count 应被判红（本轮真实 bug）',
      src: `<template><van-grid :column-count="2"><van-grid-item /></van-grid></template>`,
      expectProblems: 1,
    },
    {
      name: '栅格间距写成 gap 应被判红（真实 bug：应为 gutter）',
      src: `<template><van-grid gap="15px" column-num="2" /></template>`,
      expectProblems: 1,
    },
    {
      name: '事件、插槽、指令、class/style/aria 都不算错',
      src: `<template><van-popup :show="s" position="right" class="x" style="width:80%" aria-label="详情" @update:show="s = $event"><template #default><view /></template></van-popup></template>`,
      expectProblems: 0,
    },
    {
      name: 'v-bind 对象展开不误报',
      src: `<template><van-image v-bind="bag" /></template>`,
      expectProblems: 0,
    },
  ]
  let failed = 0
  for (const c of cases) {
    const problems = await lintSource(templateOf(c.src), c.name)
    const ok = problems.length === c.expectProblems
    console.log(`${ok ? 'PASS' : 'FAIL'}  自证：${c.name}（期望 ${c.expectProblems} 个问题，实际 ${problems.length}）`)
    if (!ok) {
      failed++
      for (const p of problems) console.log(`      ${p.msg}`)
    }
  }
  if (failed) {
    console.error(`\n自证失败 ${failed} 条：门禁逻辑本身不可信`)
    process.exit(1)
  }
  console.log('\n自证全部通过：门禁能抓到 prop 名写错，也不会误伤事件/指令/透传属性。')
}

async function main() {
  if (process.argv.includes('--selftest')) return selftest()

  if (!fs.existsSync(VANT_ES)) {
    console.error(`找不到 ${VANT_ES}，请先在 frontend-mini-program 下安装依赖`)
    process.exit(1)
  }

  const files = walkVue(SRC)
  const all = []
  for (const file of files) {
    const source = templateOf(fs.readFileSync(file, 'utf8'))
    const problems = await lintSource(source, path.relative(ROOT, file).replace(/\\/g, '/'))
    all.push(...problems)
  }

  if (!all.length) {
    console.log(`PASS  ${files.length} 个 .vue 的 van-* 属性名都与 Vant props 一致`)
    return
  }
  console.error(`FAIL  发现 ${all.length} 处 van-* 属性名不是该组件的 prop（会被静默忽略）\n`)
  for (const p of all) console.error(`  ${p.file}:${p.line}  ${p.msg}`)
  process.exit(1)
}

main().catch((e) => {
  console.error('门禁自身异常：', e)
  process.exit(1)
})
