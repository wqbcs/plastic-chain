#!/usr/bin/env node
// 后台 Element Plus 标签门禁：模板里的 el-* 必须是 Element Plus 真实存在的组件。
//
// 为什么需要：C 端刚因为 van-* 里混进 Vant 不存在的组件（van-scanner / van-timeline /
// van-view …）而出现「整块 UI 静默消失 + 测试全绿」。Vue 对未知标签不报错，只留一行 warn。
// 后台是同一套框架、同一种风险，所以给 el-* 也补一条对称的门禁。
//
// 判定：标签名去掉 el- 前缀后，能在 element-plus/es/components 下找到同名目录；
// 子组件（el-table-column、el-option、el-tab-pane 等）看 ALIAS / 前缀归属。
// 另外校验后台确实通过 app.use(ElementPlus) 全量注册（若改成按需注册，这条会提醒同步改判定）。
import { readFileSync, readdirSync, statSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const HERE = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(HERE, '..')
const APP = path.join(ROOT, 'frontend-mini-component')
const SRC = path.join(APP, 'src')
const EP = path.join(APP, 'node_modules', 'element-plus', 'es', 'components')

// 目录名与标签名不一致的已知情况（名称 -> 所属组件目录）
const ALIAS = {
  'el-option': 'select',
  'el-option-group': 'select',
  'el-tab-pane': 'tabs',
  'el-dropdown-menu': 'dropdown',
  'el-dropdown-item': 'dropdown',
  'el-form-item': 'form',
  'el-table-column': 'table',
  'el-menu-item': 'menu',
  'el-menu-item-group': 'menu',
  'el-sub-menu': 'menu',
  'el-breadcrumb-item': 'breadcrumb',
  'el-checkbox-group': 'checkbox',
  'el-checkbox-button': 'checkbox',
  'el-radio-group': 'radio',
  'el-radio-button': 'radio',
  'el-step': 'steps',
  'el-descriptions-item': 'descriptions',
  'el-timeline-item': 'timeline',
  'el-collapse-item': 'collapse',
  'el-carousel-item': 'carousel',
  'el-link': 'link',
  'el-divider': 'divider',
  'el-empty': 'empty',
  'el-result': 'result',
}

function walk(dir, out = []) {
  for (const e of readdirSync(dir)) {
    const full = path.join(dir, e)
    const s = statSync(full)
    if (s.isDirectory()) {
      if (e === 'node_modules') continue
      walk(full, out)
    } else if (/\.(vue|js|ts)$/.test(e)) {
      out.push(full)
    }
  }
  return out
}

const kebab = (n) => n.replace(/([a-z0-9])([A-Z])/g, '$1-$2').toLowerCase()

if (!statSync(EP, { throwIfNoEntry: false })) {
  console.error(`✗ 找不到 ${EP}，先在 frontend-mini-component 里安装依赖`)
  process.exit(1)
}

const dirs = readdirSync(EP).filter((d) => statSync(path.join(EP, d)).isDirectory())
const known = new Set(dirs.map(kebab))

const used = new Map()
for (const file of walk(SRC)) {
  if (/\.(test|spec)\./.test(file)) continue
  const text = readFileSync(file, 'utf8')
  for (const m of text.matchAll(/<(el-[a-z0-9-]+)/g)) {
    const tag = m[1]
    if (!used.has(tag)) used.set(tag, new Set())
    used.get(tag).add(path.relative(ROOT, file))
  }
}

if (!used.size) {
  console.error('✗ 一个 el-* 标签都没扫到 —— 扫描器坏了，结论不可用')
  process.exit(1)
}

const missing = []
for (const [tag, files] of used) {
  const base = tag.replace(/^el-/, '')
  const ok = known.has(base) || known.has(ALIAS[tag] || '') || known.has(base.split('-')[0])
  if (!ok) missing.push({ tag, files: [...files].slice(0, 3) })
}

// 注册方式自证：不再接受「全量注册」这一种形态。
// 现在后台是显式按需装配（src/element.js + src/elementStyles.js），所以这里改成更强的口径：
// 模板里出现的每一个 el-*，都必须在 element.js 的 COMPONENTS 里登记过组件名，
// 并且 elementStyles.js 里要有对应的 theme-chalk 样式 —— 漏哪一个都是一块静默消失/
// 没穿衣服的 UI，而这正是本门禁存在的理由。
// 反过来说，如果谁又改回 app.use(ElementPlus) 整包引入，这条会以「有多余登记/整包样式」
// 之外的方式暴露：整包样式文件 element-plus/dist/index.css 会被下面的样式断言抓到。
const REGISTRY = path.join(SRC, 'element.js')
const STYLES = path.join(SRC, 'elementStyles.js')
const mainSrc = readFileSync(path.join(SRC, 'main.js'), 'utf8')

function camelFromTag(tag) {
  return 'El' + tag.replace(/^el-/, '').split('-').map((s) => s.charAt(0).toUpperCase() + s.slice(1)).join('')
}
function kebabFromComponent(name) {
  // ElDropdownItem → el-dropdown-item；注意不能再前缀一次 'el-'（会拼出 el--alert）
  return 'el' + name.slice(2).replace(/([A-Z])/g, '-$1').toLowerCase()
}

let failed = false
if (missing.length) {
  failed = true
  console.error('✗ 以下 el-* 标签在 Element Plus 里不存在（页面会静默少一块）：')
  for (const m of missing) console.error(`    - ${m.tag}  ← ${m.files.join(', ')}`)
}

let registered = null
try {
  registered = new Set(
    [...readFileSync(REGISTRY, 'utf8').matchAll(/^\s{2}(El[A-Za-z]+),$/gm)].map((m) => m[1])
  )
} catch (e) {
  failed = true
  console.error(`✗ 读不到按需装配的登记文件 ${path.relative(ROOT, REGISTRY)}：${e.message}`)
}
if (registered && registered.size === 0) {
  failed = true
  console.error('✗ element.js 里没解析到任何 El* 组件 —— 解析器坏了，结论不可用')
}

const unregistered = []
if (registered) {
  for (const [tag, files] of used) {
    const name = camelFromTag(tag)
    if (!registered.has(name)) unregistered.push({ tag, name, files: [...files].slice(0, 2) })
  }
  if (unregistered.length) {
    failed = true
    console.error('✗ 以下 el-* 标签没在 src/element.js 登记（按需装配下，未登记的组件渲染为空）：')
    for (const u of unregistered) {
      console.error(`    - ${u.tag}（应登记 ${u.name}） ← ${u.files.join(', ')}`)
    }
  }
}

// 样式对账：登记了组件就必须有对应样式，否则组件在、长得像没穿衣服。
let stylesSrc = ''
try {
  stylesSrc = readFileSync(STYLES, 'utf8')
} catch (e) {
  failed = true
  console.error(`✗ 读不到样式清单 ${path.relative(ROOT, STYLES)}：${e.message}`)
}
if (stylesSrc) {
  const missingStyles = []
  for (const name of registered || []) {
    const css = kebabFromComponent(name)
    if (!stylesSrc.includes(`${css}.css`)) missingStyles.push(css)
  }
  if (missingStyles.length) {
    failed = true
    console.error('✗ 以下组件登记了但没有对应样式（组件会「没穿衣服」）：')
    for (const css of missingStyles) console.error(`    - ${css}.css  ← src/elementStyles.js`)
  }
  // 只认真正的 import 语句：注释里提到 dist/index.css 是在解释「为什么不引它」
  if (/import\s+['"]element-plus\/dist\/index\.css['"]/.test(mainSrc + stylesSrc)) {
    failed = true
    console.error('✗ 仍在引 element-plus/dist/index.css（整包样式），按需装配等于白做')
  }
}

if (failed) {
  console.error('\n✗ Element Plus 标签门禁未通过')
  process.exit(1)
}
console.log(
  `✓ frontend-mini-component：${used.size} 种 el-* 标签都存在、都已登记，且样式齐全`
)
