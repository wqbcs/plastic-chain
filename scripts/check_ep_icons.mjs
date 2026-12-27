#!/usr/bin/env node
// 后台 Element Plus 图标门禁：模板/菜单里用到的图标名必须「存在」且「已注册」。
//
// 为什么需要：这是一整类静默 bug。Vue 遇到不存在的组件标签不报错，只留一行 warn，
// 页面上就是**一块空白**，构建绿、测试绿、肉眼不点进去根本发现不了。
// 本轮真实案例：BigScreenView.vue 的封榜横幅写了 <el-icon><Snowflake /></el-icon>，
// 而 @element-plus/icons-vue@2.3.2 根本没有导出 Snowflake —— 那个图标从上线起就是空的。
// 它之所以一直没被发现，正是因为 main.js 当时用 `import * as` 全量注册，真实图标全在，
// 唯独这一个名字凭空不存在；改成按需注册时构建才把它吼出来。
//
// 三条判定：
//   A 图标名必须在 @element-plus/icons-vue 的导出名单里（否则是「名字不存在」）；
//   B 在 A 成立的前提下，若该文件没有局部 import（即靠全局注册解析），
//     必须已出现在 src/main.js 的 ICONS 清单里（否则是「存在但没注册」）；
//   C ICONS 清单里不能有没人用的名字（禁止清单腐化：注册了就占体积，没用就该删）。
//
// 用法：
//   node scripts/check_ep_icons.mjs            正常校验
//   node scripts/check_ep_icons.mjs --selftest 负向自检（塞假名字，必须报红）
import { readFileSync, readdirSync, statSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const HERE = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(HERE, '..')
const APP = path.join(ROOT, 'frontend-mini-component')
const SRC = path.join(APP, 'src')
const ICONS_DIST = path.join(APP, 'node_modules', '@element-plus', 'icons-vue', 'dist', 'index.js')
const SELFTEST = process.argv.includes('--selftest')

function walk(dir, out = []) {
  for (const e of readdirSync(dir)) {
    const full = path.join(dir, e)
    const s = statSync(full)
    if (s.isDirectory()) {
      if (e === 'node_modules') continue
      walk(full, out)
    } else if (/\.(vue|js|ts)$/.test(e) && !/\.(test|spec)\./.test(e)) {
      out.push(full)
    }
  }
  return out
}

if (!statSync(ICONS_DIST, { throwIfNoEntry: false })) {
  console.error(`✗ 找不到 ${ICONS_DIST}，先在 frontend-mini-component 里安装依赖`)
  process.exit(1)
}

// 1) 图标包的真实导出名单
const iconSrc = readFileSync(ICONS_DIST, 'utf8')
const exported = new Set()
for (const m of iconSrc.matchAll(/export\s*\{([^}]+)\}/g)) {
  for (const part of m[1].split(',')) {
    const name = part.trim().split(/\s+as\s+/).pop()?.trim()
    if (name) exported.add(name)
  }
}
if (exported.size < 100) {
  console.error(`✗ 只解析到 ${exported.size} 个图标导出 —— 解析器坏了，结论不可用`)
  process.exit(1)
}

// 2) main.js 的全局注册清单（ICONS = { ... } 的键）
const mainSrc = readFileSync(path.join(SRC, 'main.js'), 'utf8')
const iconsBlock = mainSrc.match(/const\s+ICONS\s*=\s*\{([\s\S]*?)\n\}/)
if (!iconsBlock) {
  console.error('✗ src/main.js 里找不到 `const ICONS = { ... }` —— 门禁口径需要同步更新')
  process.exit(1)
}
const registered = new Set()
for (const part of iconsBlock[1].split(/[,\n]/)) {
  const key = part.trim().split(':')[0].trim()
  if (/^[A-Z][A-Za-z0-9]+$/.test(key)) registered.add(key)
}
if (!registered.size) {
  console.error('✗ ICONS 清单解析为空 —— 解析器坏了，结论不可用')
  process.exit(1)
}

// 3) 扫描使用点：<el-icon><Xxx、icon: 'Xxx'
const used = new Map() // name -> Set(files)
const localImport = new Map() // file -> Set(name)
for (const file of walk(SRC)) {
  const text = readFileSync(file, 'utf8')
  const rel = path.relative(ROOT, file).replace(/\\/g, '/')

  const names = new Set()
  for (const m of text.matchAll(/<el-icon[^>]*>\s*<([A-Z][A-Za-z0-9]+)/g)) names.add(m[1])
  for (const m of text.matchAll(/\bicon:\s*'([A-Z][A-Za-z0-9]+)'/g)) names.add(m[1])
  for (const n of names) {
    if (!used.has(n)) used.set(n, new Set())
    used.get(n).add(rel)
  }

  // 该文件是否局部 import 了图标（局部导入的不依赖全局注册）
  const imp = text.match(/import\s*\{([^}]+)\}\s*from\s*['"]@element-plus\/icons-vue['"]/)
  if (imp) localImport.set(rel, new Set(imp[1].split(',').map((s) => s.trim()).filter(Boolean)))
}

if (!used.size) {
  console.error('✗ 一个图标使用点都没扫到 —— 扫描器坏了，结论不可用')
  process.exit(1)
}

if (SELFTEST) {
  // 负向自检：假名字必须一路红到底
  used.set('NoSuchIconXyz', new Set(['<selftest>']))
  registered.delete([...registered][0])
}

const notExported = []
const notRegistered = []
for (const [name, files] of used) {
  if (!exported.has(name)) {
    notExported.push({ name, files: [...files] })
    continue
  }
  const needsGlobal = [...files].filter((f) => !(localImport.get(f)?.has(name)))
  if (needsGlobal.length && !registered.has(name)) {
    notRegistered.push({ name, files: needsGlobal })
  }
}

const unusedRegistered = [...registered].filter((n) => !used.has(n))

let failed = false
if (notExported.length) {
  failed = true
  console.error('✗ 以下图标名在 @element-plus/icons-vue 里不存在（页面上会是一块空白）：')
  for (const m of notExported) console.error(`    - ${m.name}  ← ${m.files.join(', ')}`)
}
if (notRegistered.length) {
  failed = true
  console.error('✗ 以下图标存在但没在 src/main.js 的 ICONS 里注册（模板靠全局解析，运行时空白）：')
  for (const m of notRegistered) console.error(`    - ${m.name}  ← ${m.files.join(', ')}`)
}
if (unusedRegistered.length) {
  failed = true
  console.error('✗ 以下图标注册了但没人用（白占体积，删掉或补上使用点）：')
  for (const n of unusedRegistered) console.error(`    - ${n}`)
}

if (failed) {
  console.error('\n✗ Element Plus 图标门禁未通过')
  process.exit(1)
}
console.log(
  `✓ frontend-mini-component：${used.size} 个图标名都存在且已注册（全局注册 ${registered.size} 个，包内导出 ${exported.size} 个）`,
)
