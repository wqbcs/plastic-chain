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

// 注册方式自证：全量注册才能用这些标签；改成按需注册时这里会先红
// 允许带 options（目前是 { locale: zhCn }），否则「挂中文语言包」这种纯增强改动会被门禁误判成「改成按需注册」
const mainSrc = readFileSync(path.join(SRC, 'main.js'), 'utf8')
const fullRegister = /app\.use\(ElementPlus\s*[,)]/.test(mainSrc)

let failed = false
if (missing.length) {
  failed = true
  console.error('✗ 以下 el-* 标签在 Element Plus 里不存在（页面会静默少一块）：')
  for (const m of missing) console.error(`    - ${m.tag}  ← ${m.files.join(', ')}`)
}
if (!fullRegister) {
  failed = true
  console.error('✗ src/main.js 里没有 app.use(ElementPlus)：若改成按需注册，请同步升级本门禁的判定口径')
}

if (failed) {
  console.error('\n✗ Element Plus 标签门禁未通过')
  process.exit(1)
}
console.log(`✓ frontend-mini-component：${used.size} 种 el-* 标签都存在，且 Element Plus 已全量注册`)
