/**
 * Vant 标签体检：模板里用了、但当前 Vant 版本里不存在的 van-* 标签。
 *
 * 为什么需要它：Vue 对未知标签**不报错**——它退化成自定义元素，什么也不渲染，
 * 只在控制台留一行 "Failed to resolve component"。结果是页面「看起来少了块东西」，
 * 而单元测试因为 stub 掉了 van-* 也照样绿。
 *
 * 真实案例（2026-12-27 体检）：Mall.vue 用了 Vant 2 时代的 `van-drawer` / `van-label` /
 * `van-view`，Trace.vue 还多用了 `van-scanner` / `van-timeline` —— Vant 4 里都没有。
 *
 * 用法：node scripts/check_vant_tags.mjs [--frontend=frontend-mini-program]
 * 退出码：0 = 干净；1 = 有未知标签（打印标签与所在文件）。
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

const found = new Map()
for (const file of walk(SRC)) {
  const text = readFileSync(file, 'utf8')
  for (const m of text.matchAll(/<(van-[a-z0-9-]+)/g)) {
    const tag = m[1]
    if (have.has(tag.slice(4))) continue
    if (!found.has(tag)) found.set(tag, [])
    const rel = relative(SRC, file)
    if (!found.get(tag).includes(rel)) found.get(tag).push(rel)
  }
}

if (!found.size) {
  console.log(`✓ ${ROOT}：模板里的 van-* 标签在 Vant 里都存在`)
  process.exit(0)
}

console.error(`✗ ${ROOT}：${found.size} 种 van-* 标签在 Vant 里不存在（页面会静默少一块）`)
for (const [tag, files] of [...found].sort()) console.error(`  ${tag.padEnd(20)} <- ${files.join(', ')}`)
console.error('  处置：换成 Vant 4 存在的组件（van-popup / van-uploader / 自绘列表），或改成普通 div/span。')
process.exit(1)
