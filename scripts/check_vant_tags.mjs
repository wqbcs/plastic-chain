/**
 * Vant 体检（两件事，任一不过即红）：
 *
 * 1. 模板里用到的 van-* 必须是当前 Vant 版本真实存在的组件。
 *    Vue 对未知标签**不报错**——它退化成自定义元素，什么也不渲染，只在控制台留一行
 *    "Failed to resolve component"。页面「看起来少了块东西」，而单测因为 stub 掉了 van-* 照样绿。
 *    真实案例（2026-12-27）：Mall.vue 用了 Vant 2 时代的 van-drawer / van-label / van-view，
 *    Trace.vue 还多用了 van-scanner / van-timeline —— Vant 4 里都没有。
 *
 * 2. 用到的每个组件都必须在 src/plugins/vant.js 里注册过。
 *    从 app.use(Vant) 改成按需注册后，新页面写了个没注册的 van-xxx，结果与第 1 条一样静默，
 *    但 Vant 里确实有这个组件，光比对目录查不出来。
 *
 * 用法：node scripts/check_vant_tags.mjs [--frontend=frontend-mini-program]
 * 退出码：0 = 干净；1 = 有问题（打印标签与所在文件）。
 */
import { readdirSync, readFileSync, statSync, existsSync } from 'node:fs'
import { join, relative } from 'node:path'

const args = new Map(
  process.argv.slice(2).map((a) => {
    const [k, v] = a.replace(/^--/, '').split('=')
    return [k, v === undefined ? 'true' : v]
  })
)

const ROOT = args.get('frontend') || 'frontend-mini-program'
const SRC = join(ROOT, 'src')
const VANT_ES = join(ROOT, 'node_modules', 'vant', 'es')
const PLUGIN = join(SRC, 'plugins', 'vant.js')

if (!existsSync(VANT_ES)) {
  console.error(`✗ 找不到 ${VANT_ES}，先在 ${ROOT} 里 npm install`)
  process.exit(1)
}

const have = new Set(readdirSync(VANT_ES).filter((d) => statSync(join(VANT_ES, d)).isDirectory()))

function walk(dir, out = []) {
  for (const e of readdirSync(dir)) {
    const p = join(dir, e)
    if (statSync(p).isDirectory()) walk(p, out)
    else if (p.endsWith('.vue')) out.push(p)
  }
  return out
}

// 模板里用到的标签 → 出现位置
const used = new Map()
for (const file of walk(SRC)) {
  const text = readFileSync(file, 'utf8')
  for (const m of text.matchAll(/<(van-[a-z0-9-]+)/g)) {
    const tag = m[1]
    if (!used.has(tag)) used.set(tag, [])
    const rel = relative(SRC, file)
    if (!used.get(tag).includes(rel)) used.get(tag).push(rel)
  }
}

// plugins/vant.js 里注册过的组件名（PascalCase → kebab-case）
function registeredTags() {
  if (!existsSync(PLUGIN)) return new Set()
  const text = readFileSync(PLUGIN, 'utf8')
  const body = text.slice(text.indexOf('VANT_COMPONENTS'))
  const names = new Set()
  for (const m of body.matchAll(/^\s{2}([A-Z][A-Za-z0-9]*),\s*$/gm)) {
    names.add(m[1].replace(/([a-z0-9])([A-Z])/g, '$1-$2').toLowerCase())
  }
  return names
}
const registered = registeredTags()

const missingInVant = new Map()
const notRegistered = new Map()
for (const [tag, files] of used) {
  if (!have.has(tag.slice(4))) missingInVant.set(tag, files)
  else if (!registered.has(tag.slice(4))) notRegistered.set(tag, files)
}

if (!missingInVant.size && !notRegistered.size) {
  console.log(`✓ ${ROOT}：${used.size} 种 van-* 标签都存在且已按需注册`)
  process.exit(0)
}

if (missingInVant.size) {
  console.error(`✗ ${ROOT}：${missingInVant.size} 种 van-* 标签在当前 Vant 版本里不存在（页面会静默少一块）`)
  for (const [tag, files] of [...missingInVant].sort()) console.error(`  ${tag.padEnd(20)} <- ${files.join(', ')}`)
  console.error('  处置：换成 Vant 存在的组件（van-popup / van-uploader / 自绘列表），或改成普通 div/span。')
}
if (notRegistered.size) {
  console.error(`✗ ${ROOT}：${notRegistered.size} 种 van-* 标签没有在 src/plugins/vant.js 注册（同样会渲染成空壳）`)
  for (const [tag, files] of [...notRegistered].sort()) console.error(`  ${tag.padEnd(20)} <- ${files.join(', ')}`)
  console.error('  处置：在 plugins/vant.js 里补 import 组件与 `vant/es/<name>/style/index`。')
}
process.exit(1)
