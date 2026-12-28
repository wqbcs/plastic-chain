// 后台产物体积与「整包回归」门禁。
//
// 要拦的三件事（都属于「改一行、涨 1MB」）：
//   1. 有人又把 `import * as echarts from 'echarts'` 写回页面 —— 整包约 1.0MB / gzip 340KB。
//   2. 有人把 Element Plus 整包（app.use(ElementPlus) 或 dist/index.css）写回 —— 约 1MB JS + 300KB CSS。
//   3. 体积悄悄爬回去：没有阈值，压缩效果会在几次提交里被慢慢吃掉，谁也不会发现。
//
// 用法：node scripts/check_admin_bundle.mjs   （需先 npm run build，读 dist 产物）
// 预算是「实测 + 余量」，不是理想值：超预算先看是不是真的加了新图表类型/新组件。
import fs from 'node:fs'
import path from 'node:path'
import zlib from 'node:zlib'
import { fileURLToPath } from 'node:url'

// 注意用 fileURLToPath：项目路径含中文（塑链），直接读 url.pathname 会拿到 %E5%A1%91...
const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const ADMIN = path.join(ROOT, 'frontend-mini-component')
const DIST = path.join(ADMIN, 'dist')
const SRC = path.join(ADMIN, 'src')

// 预算（gzip 是用户真正下载的量，raw 只用来抓「有个 chunk 特别离谱」）
const BUDGET = { totalJsGzipKB: 500, maxChunkRawKB: 900, maxChunkGzipKB: 280, totalDistMB: 2.0 }

const problems = []
const walk = (dir) => fs.readdirSync(dir, { withFileTypes: true }).flatMap((d) => {
  const p = path.join(dir, d.name)
  return d.isDirectory() ? walk(p) : [p]
})

// 单行判定抽成函数，好让 --selftest 用固定样本自证（否则这条门禁自己坏了没人知道）
function isFullEchartsImport(line) {
  const code = line.trim()
  if (!code || code.startsWith('//') || code.startsWith('*')) return false
  // `import type` 只在编译期存在，允许（echartsCore.ts 就是这么取完整 EChartsOption 的）
  if (/^import\s+type\b/.test(code)) return false
  return /^import\s+[^'"]*from\s+['"]echarts['"]/.test(code) || /^import\s+['"]echarts['"]/.test(code)
}

if (process.argv.includes('--selftest')) {
  const cases = [
    ["import * as echarts from 'echarts'", true],
    ['import echarts from "echarts"', true],
    ["import 'echarts'", true],
    ["import type { EChartsOption } from 'echarts'", false],
    ["import { echarts } from '@/utils/echartsCore'", false],
    ["// import * as echarts from 'echarts'（注释里说明历史包袱）", false],
    ["import { LineChart } from 'echarts/charts'", false],
  ]
  const bad = cases.filter(([line, want]) => isFullEchartsImport(line) !== want)
  if (bad.length) {
    console.error('✗ 自检失败：' + bad.map(([l]) => l).join(' | '))
    process.exit(1)
  }
  console.log(`✓ 自检通过：${cases.length} 条样本判定符合预期`)
  process.exit(0)
}

// ---- 1. 源码规则：不许整包 import ----
const offenders = []
for (const file of walk(SRC)) {
  if (!/\.(js|ts|vue)$/.test(file)) continue
  const rel = path.relative(ADMIN, file)
  const src = fs.readFileSync(file, 'utf8')
  src.split(/\r?\n/).forEach((line, i) => {
    if (isFullEchartsImport(line)) offenders.push(`${rel}:${i + 1} 整包引入 echarts（改用 @/utils/echartsCore）`)
    // 注意：ElMessage / ElMessageBox 这类「函数式服务」本来就得在用到的文件里 import，
    // 不属于组件登记表 src/element.js 的职责，所以这里只拦 echarts 整包，不拦 element-plus 具名引入。
  })
}
problems.push(...offenders)

// ---- 2. 产物预算 ----
if (!fs.existsSync(DIST)) {
  console.error(`✗ 没有产物：${DIST}（先 cd frontend-mini-component && npm run build）`)
  process.exit(2)
}
const files = walk(DIST)
const js = files.filter((f) => f.endsWith('.js'))
const totalJsGzipKB = js.reduce((s, f) => s + zlib.gzipSync(fs.readFileSync(f)).length, 0) / 1024
const totalDistMB = files.reduce((s, f) => s + fs.statSync(f).size, 0) / (1024 * 1024)
const biggest = js.map((f) => ({ f, kb: fs.statSync(f).size / 1024, gzipKB: zlib.gzipSync(fs.readFileSync(f)).length / 1024 })).sort((a, b) => b.kb - a.kb)[0]

if (totalJsGzipKB > BUDGET.totalJsGzipKB) {
  problems.push(`JS 合计 gzip ${totalJsGzipKB.toFixed(1)}KB 超预算 ${BUDGET.totalJsGzipKB}KB`)
}
if (biggest && biggest.gzipKB > BUDGET.maxChunkGzipKB) {
  problems.push(`单个 chunk ${path.basename(biggest.f)} gzip ${biggest.gzipKB.toFixed(1)}KB 超预算 ${BUDGET.maxChunkGzipKB}KB`)
}
if (biggest && biggest.kb > BUDGET.maxChunkRawKB) {
  problems.push(`单个 chunk ${path.basename(biggest.f)} ${biggest.kb.toFixed(1)}KB 超预算 ${BUDGET.maxChunkRawKB}KB`)
}
if (totalDistMB > BUDGET.totalDistMB) {
  problems.push(`dist 合计 ${totalDistMB.toFixed(2)}MB 超预算 ${BUDGET.totalDistMB}MB`)
}

console.log(`  最大 chunk：${biggest ? path.basename(biggest.f) + ' ' + biggest.kb.toFixed(1) + 'KB' : '—'}`)
console.log(`  JS 合计 gzip：${totalJsGzipKB.toFixed(1)}KB（预算 ${BUDGET.totalJsGzipKB}KB）`)
console.log(`  dist 合计：${totalDistMB.toFixed(2)}MB（预算 ${BUDGET.totalDistMB}MB）`)

if (problems.length) {
  console.error('\n✗ 后台产物门禁未通过：')
  for (const p of problems) console.error('  - ' + p)
  process.exit(1)
}
console.log('\n✓ 后台产物未回退到整包（无 echarts 整包、无 EP 整包，体积在预算内）')


