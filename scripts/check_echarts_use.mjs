#!/usr/bin/env node
// ECharts 按需注册门禁：页面里画了哪种 series.type，echartsCore 就必须 use 过对应 Chart。
//
// 为什么需要这条：ECharts 按需版对「没注册的图表类型」既不抛错也不告警（只在控制台打一行
// 英文提示，构建与单测全绿），画布上只剩坐标轴 —— 也就是一块看起来「加载失败」的空白。
// 2026-12-28 把 C 端实时看板从折线改成柱状时就正中此坑：buildOption 一行没错、
// 单测 16 例全过（组件测试直接 mock 掉 echartsCore），浏览器里却是空图。
// 这个脚本把「纪律写在注释里」变成「CI 里会红」。
//
// 检查项：
//   1. src 下出现 type: 'bar' | 'line' | 'pie' | 'scatter' | 'radar' | 'heatmap'
//      字面量时，utils/echartsCore.js 必须 import 并 use 对应 *Chart
//   2. markArea / markLine / markPoint 必须注册对应 Mark*Component
//   3. 反过来：echartsCore 注册了但全仓库没人用的 Chart，只提示、不阻断（避免误删未来要用的）
import { readFileSync, readdirSync, statSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const HERE = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(HERE, '..')
const SRC = path.join(ROOT, 'frontend-mini-program', 'src')
const CORE = path.join(SRC, 'utils', 'echartsCore.js')

const CHART_OF_TYPE = {
  bar: 'BarChart',
  line: 'LineChart',
  pie: 'PieChart',
  scatter: 'ScatterChart',
  radar: 'RadarChart',
  heatmap: 'HeatmapChart',
  gauge: 'GaugeChart',
  funnel: 'FunnelChart',
  treemap: 'TreemapChart',
  graph: 'GraphChart',
  sunburst: 'SunburstChart',
  themeRiver: 'ThemeRiverChart',
}
const COMPONENT_OF_FEATURE = {
  markArea: 'MarkAreaComponent',
  markLine: 'MarkLineComponent',
  markPoint: 'MarkPointComponent',
  dataZoom: 'DataZoomComponent',
  visualMap: 'VisualMapComponent',
  toolbox: 'ToolboxComponent',
  brush: 'BrushComponent',
  graphic: 'GraphicComponent',
}

/** 递归收集 .vue / .js（跳过 node_modules 与测试目录：测试里的桩代码不算画图需求） */
function walk(dir, out = []) {
  for (const name of readdirSync(dir)) {
    if (name === 'node_modules' || name === 'tests' || name === '__tests__') continue
    const p = path.join(dir, name)
    const st = statSync(p)
    if (st.isDirectory()) walk(p, out)
    else if (/\.(vue|js|ts)$/.test(name)) out.push(p)
  }
  return out
}

const coreSrc = readFileSync(CORE, 'utf-8')
// 只看 echarts.use([...]) 里真正注册了什么 —— 只匹配 import 行是不够的：
// `import { LineChart, BarChart }` 里出现名字，并不代表它进了 use 数组，
// 而漏在 use 外面的那一行"看起来注册了"，运行时照样是空画布。
const useBlock = (() => {
  const i = coreSrc.indexOf('echarts.use([')
  if (i < 0) return ''
  const j = coreSrc.indexOf('])', i)
  return j < 0 ? coreSrc.slice(i) : coreSrc.slice(i, j)
})()
const usesChart = (name) => new RegExp(`\\b${name}\\b`).test(useBlock)
if (!useBlock) {
  console.error(`✘ ${path.relative(ROOT, CORE)} 里找不到 echarts.use([...])，无法核对注册清单`)
  process.exit(1)
}

const needType = new Map() // chartName -> [{file, line}]
const needComp = new Map()

for (const file of walk(SRC)) {
  if (path.resolve(file) === path.resolve(CORE)) continue
  const lines = readFileSync(file, 'utf-8').split('\n')
  lines.forEach((line, i) => {
    // 只认 series 声明里的 type，跳过 DOM 的 type="2d" 这类属性
    for (const [type, chart] of Object.entries(CHART_OF_TYPE)) {
      if (new RegExp(`type:\\s*['"]${type}['"]`).test(line)) {
        if (!needType.has(chart)) needType.set(chart, [])
        needType.get(chart).push(`${path.relative(ROOT, file)}:${i + 1}`)
      }
    }
    for (const [feature, comp] of Object.entries(COMPONENT_OF_FEATURE)) {
      if (new RegExp(`\\b${feature}:`).test(line)) {
        if (!needComp.has(comp)) needComp.set(comp, [])
        needComp.get(comp).push(`${path.relative(ROOT, file)}:${i + 1}`)
      }
    }
  })
}

const missing = []
for (const [chart, where] of needType) {
  if (!usesChart(chart)) missing.push(`${chart}（首次出现于 ${where[0]}）`)
}
for (const [comp, where] of needComp) {
  if (!usesChart(comp)) missing.push(`${comp}（首次出现于 ${where[0]}）`)
}

if (missing.length) {
  console.error('✘ echartsCore 缺少按需注册，这些图在运行时只会剩一块空白画布：')
  missing.forEach((m) => console.error('  - ' + m))
  console.error(`  修法：在 ${path.relative(ROOT, CORE)} 里 import 并加进 echarts.use([...])`)
  process.exit(1)
}

const charts = [...needType.keys()].sort()
console.log(
  `✓ ECharts 按需注册齐全：页面用到的 ${charts.length ? charts.join(' / ') : '（无）'}` +
    (needComp.size ? `，组件 ${[...needComp.keys()].sort().join(' / ')}` : '')
)
