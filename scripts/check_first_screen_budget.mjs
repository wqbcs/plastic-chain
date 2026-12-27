/**
 * 首屏预算门禁（P2-1b 的落地形式）。
 *
 * 为什么要有它：ADR-031 把首屏从 1909KB 压到 653KB，是一次性的手工实测。
 * 只要没人守着，「顺手 import 一个大库」就会把它加回来，而且 CI 不会红——
 * 体积回归是最不容易被 review 发现的那类退化。
 *
 * 口径：`index.html` 里被 **同步引用** 的资源（<script src>、<link rel=modulepreload|stylesheet>）
 * 就是首屏必下字节。页面 chunk 的懒加载、语言词典的按需加载不在其中，这是有意的：
 * 我们要守的是「打开任意一页先花多少」，不是整站总量。
 *
 * 用法：
 *   node scripts/check_first_screen_budget.mjs                     # 读 frontend-mini-program/dist
 *   node scripts/check_first_screen_budget.mjs --dist=<目录>
 *   node scripts/check_first_screen_budget.mjs --budget-kb=560 --gzip-kb=200
 *
 * 预算数字的来历：ADR-031 把首屏从 1909KB 压到 653KB，Vant 按需注册后又降到 493KB；
 * 预算取「当前值 + 约 10% 余量」，谁想把数字往上调，必须在 ADR 里写清楚为什么。
 *
 * 退出码：0 = 在预算内；1 = 超预算（打印明细，指出超了多少）。
 */
import { readFileSync, statSync, existsSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { gzipSync } from 'node:zlib'

const args = new Map(
  process.argv.slice(2).map((a) => {
    const [k, v] = a.replace(/^--/, '').split('=')
    return [k, v === undefined ? 'true' : v]
  })
)

const DIST = resolve(args.get('dist') || 'frontend-mini-program/dist')
const BUDGET_KB = Number(args.get('budget-kb') || 560)
const GZIP_BUDGET_KB = Number(args.get('gzip-kb') || 200)

if (!existsSync(join(DIST, 'index.html'))) {
  console.error(`✗ 找不到 ${join(DIST, 'index.html')}，先构建：npx vite build`)
  process.exit(1)
}

const html = readFileSync(join(DIST, 'index.html'), 'utf8')

/** 同步引用的资源：src= 与 modulepreload/stylesheet 的 href= */
const refs = new Set()
for (const m of html.matchAll(/<script[^>]+src="([^"]+)"/g)) refs.add(m[1])
for (const m of html.matchAll(/<link[^>]+rel="(?:modulepreload|stylesheet)"[^>]*href="([^"]+)"/g)) refs.add(m[1])
for (const m of html.matchAll(/<link[^>]+href="([^"]+)"[^>]*rel="(?:modulepreload|stylesheet)"/g)) refs.add(m[1])

const rows = []
let rawTotal = 0
let gzipTotal = 0
for (const ref of [...refs].sort()) {
  if (!ref.startsWith('/')) continue // 外链（字体 CDN 之类）不计入
  const file = join(DIST, ref.replace(/^\//, ''))
  if (!existsSync(file)) continue
  const buf = readFileSync(file)
  const gz = gzipSync(buf, { level: 9 }).length
  rawTotal += buf.length
  gzipTotal += gz
  rows.push({ name: ref.replace(/^\/assets\//, ''), raw: buf.length, gzip: gz })
}

const kb = (n) => `${(n / 1024).toFixed(1)} KB`
const pad = (s, n) => String(s).padEnd(n)
console.log(`首屏预算检查：${DIST}`)
console.log(`${pad('资源', 36)}${pad('原始', 12)}${pad('gzip', 12)}`)
for (const r of rows) console.log(`${pad(r.name, 36)}${pad(kb(r.raw), 12)}${pad(kb(r.gzip), 12)}`)
console.log(`${pad('合计 ' + rows.length + ' 个文件', 36)}${pad(kb(rawTotal), 12)}${pad(kb(gzipTotal), 12)}`)
console.log(`预算：原始 ≤ ${BUDGET_KB} KB，gzip ≤ ${GZIP_BUDGET_KB} KB`)

const over = []
if (rawTotal / 1024 > BUDGET_KB) over.push(`原始 ${kb(rawTotal)} 超出 ${(rawTotal / 1024 - BUDGET_KB).toFixed(1)} KB`)
if (gzipTotal / 1024 > GZIP_BUDGET_KB) over.push(`gzip ${kb(gzipTotal)} 超出 ${(gzipTotal / 1024 - GZIP_BUDGET_KB).toFixed(1)} KB`)

if (over.length) {
  console.error(`✗ 首屏预算超了：${over.join('；')}`)
  console.error('  处置顺序：先把库挪出首屏（运行时 import）→ 再看能不能按语言/页面拆 → 最后才动预算数字。')
  process.exit(1)
}
console.log('✓ 首屏在预算内')
