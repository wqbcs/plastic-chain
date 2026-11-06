#!/usr/bin/env node
/**
 * 硬编码中文文案扫描（P1-4，技术债计量，非阻断）
 *
 * check_i18n_keys.mjs 只校验「已登记的 key 是否存在」，无法发现页面里直接写成
 * 中文的文案。这类文案在切换语言时不会跟随，是 i18n 覆盖率的真实缺口。
 *
 * 口径：把 .vue/.js 中「注释以外的中文连续片段」按片段计数。计的是份数而不是
 * 行数，因为同一行常挤着多个文案（如 `placeholder` + 标题 + 按钮）。
 *
 * 棘轮语义（只减不增）：基线 scripts/i18n_hardcoded_baseline.json 记录当前总量，
 * `--check` 下总量变大即失败；文案迁移/删除后可 `--update-baseline` 收敛基线。
 * 默认运行只打印报告、永远 exit 0——本轮先让存量可见，待 vue-tsc 转硬门禁时
 * 再评估是否并入 CI，避免一次性大改。
 *
 * 用法：
 *   node scripts/scan_hardcoded_i18n.mjs                  # 报告（非阻断）
 *   node scripts/scan_hardcoded_i18n.mjs --check          # 棘轮校验
 *   node scripts/scan_hardcoded_i18n.mjs --update-baseline
 */
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const SRC_DIR = path.join(ROOT, 'frontend-mini-program', 'src')
const BASELINE_FILE = path.join(ROOT, 'scripts', 'i18n_hardcoded_baseline.json')

// 词条数据源本身必然是中文，不计入；测试里的中文断言同样是特性而非缺口。
const SKIP_DIRS = new Set(['locale', 'node_modules', 'static', 'assets'])
const SKIP_RE = /(\.test\.|\.spec\.|[\\/]tests?[\\/])/

const CJK_RUN = /[\u4e00-\u9fff]+/g

function stripComments(text) {
  return text
    .replace(/<!--[\s\S]*?-->/g, '')
    .replace(/\/\*[\s\S]*?\*\//g, '')
    .replace(/(^|[^:'"`])\/\/[^\n]*/g, '$1')
}

function scanFile(file) {
  const raw = fs.readFileSync(file, 'utf8')
  const runs = stripComments(raw).match(CJK_RUN) || []
  return runs.length
}

function collect(dir, out = []) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      if (SKIP_DIRS.has(entry.name) || entry.name.startsWith('.')) continue
      collect(full, out)
    } else if (/\.(vue|js|ts)$/.test(entry.name) && !SKIP_RE.test(full)) {
      const count = scanFile(full)
      if (count > 0) out.push({ file: path.relative(ROOT, full), count })
    }
  }
  return out
}

const files = collect(SRC_DIR).sort((a, b) => b.count - a.count || a.file.localeCompare(b.file))
const total = files.reduce((sum, f) => sum + f.count, 0)

const updateMode = process.argv.includes('--update-baseline')
if (updateMode) {
  const baseline = {
    _meta: {
      purpose: '硬编码中文文案存量棘轮基线（只减不增）。迁移后运行 --update-baseline 收敛。',
      updated_at: new Date().toISOString().slice(0, 10),
      metric: '注释以外的中文连续片段数（不含 src/locale、测试、静态资源）',
    },
    total,
    by_file: Object.fromEntries(files.map((f) => [f.file, f.count])),
  }
  fs.writeFileSync(BASELINE_FILE, JSON.stringify(baseline, null, 2) + '\n')
  console.log(`baseline 已更新：${total} 处硬编码中文，覆盖 ${files.length} 个文件`)
  process.exit(0)
}

console.log(`硬编码中文文案：${total} 处，覆盖 ${files.length} 个文件（注释与 src/locale 不计）`)
for (const f of files.slice(0, 20)) console.log(`  ${String(f.count).padStart(4)}  ${f.file}`)
if (files.length > 20) console.log(`  … 其余 ${files.length - 20} 个文件省略`)

if (!process.argv.includes('--check')) {
  console.log('提示：默认模式仅报告。棘轮校验请加 --check，收敛基线请加 --update-baseline。')
  process.exit(0)
}

if (!fs.existsSync(BASELINE_FILE)) {
  console.error('✘ 缺少基线文件，请先运行 --update-baseline')
  process.exit(1)
}
const baseline = JSON.parse(fs.readFileSync(BASELINE_FILE, 'utf8'))
if (total > baseline.total) {
  console.error(`✘ 硬编码中文新增 ${total - baseline.total} 处（${baseline.total} → ${total}），只减不增`)
  for (const f of files) {
    const prev = baseline.by_file[f.file] || 0
    if (f.count > prev) console.error(`    - ${f.file}: ${prev} → ${f.count}`)
  }
  process.exit(1)
}
console.log(`✔ 未超出基线（${baseline.total} → ${total}）`)
