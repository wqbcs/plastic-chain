#!/usr/bin/env node
// =============================================================================
// 塑链 · 对外签名「双实现交叉」门禁
// -----------------------------------------------------------------------------
// 为什么要它：`verify-offline.mjs` 是我们写的，页面上的本机验签也是我们写的。
// 如果只有这两条，「可离线验证」实际含义是「改信我们的工具」。
// 所以另有一份**零依赖、不复用本项目代码**的 Python 实现
// （docs/verify/verify_without_our_code.py，自己写的 JCS 与 Ed25519）。
//
// 本门禁把两者绑在**同一份固定样例**上：
//   - 正常样例：两边的退出码都必须是 0（结论：有效）
//   - 篡改样例：两边的退出码都必须非 0（结论：无效）
// 任何一边偷偷改了载荷口径（比如加个字段却没两边同步），这里立刻红。
//
// 退出码：0 通过；1 失败；python 不可用时打印 skip 并返回 0（不让环境卡住 CI）。
// =============================================================================
import { spawnSync } from 'node:child_process'
import { existsSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const HERE = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(HERE, '..')
const FIX = path.join(ROOT, 'docs', 'verify', 'fixtures')
const GOOD = path.join(FIX, 'passport-sample.json')
const BAD = path.join(FIX, 'passport-sample-tampered.json')
const JWKS = path.join(FIX, 'jwks-sample.json')
const PY = path.join(ROOT, 'docs', 'verify', 'verify_without_our_code.py')
const NODE_TOOL = path.join(ROOT, 'tools', 'verify-offline.mjs')

function run(cmd, args) {
  const r = spawnSync(cmd, args, { cwd: ROOT, encoding: 'utf8' })
  return { code: r.status, out: `${r.stdout || ''}${r.stderr || ''}`.trim(), err: r.error }
}

function pickPython() {
  for (const cmd of ['python', 'python3']) {
    const r = run(cmd, ['--version'])
    if (!r.err && r.code === 0) return cmd
  }
  return ''
}

const problems = []

for (const f of [GOOD, BAD, JWKS, PY, NODE_TOOL]) {
  if (!existsSync(f)) problems.push(`缺少样例/工具：${path.relative(ROOT, f)}`)
}
if (problems.length) {
  for (const p of problems) console.error(`✗ ${p}`)
  process.exit(1)
}

// 1) 本项目 Node 工具：正常 0、篡改非 0
const nGood = run(process.execPath, [NODE_TOOL, `--passport=${GOOD}`, `--jwks=${JWKS}`])
const nBad = run(process.execPath, [NODE_TOOL, `--passport=${BAD}`, `--jwks=${JWKS}`])
if (nGood.code !== 0) problems.push(`Node 工具对正常样例判失败（应为有效）：${nGood.out}`)
if (nBad.code === 0) problems.push('Node 工具对篡改样例判有效（必须失败）')

// 2) 独立 Python 实现：正常 0、篡改非 0
const py = pickPython()
if (!py) {
  console.log('· 本机没有 python，跳过独立实现交叉（CI 上会跑）')
} else {
  const pGood = run(py, [PY, GOOD, JWKS])
  const pBad = run(py, [PY, BAD, JWKS])
  if (pGood.code !== 0) problems.push(`独立实现对正常样例判失败（应为有效）：${pGood.out}`)
  if (pBad.code === 0) problems.push('独立实现对篡改样例判有效（必须失败）')
  // 3) 两边结论必须一致（同有效/同无效），否则说明有一边的口径漂了
  if (nGood.code === 0 && pGood.code !== 0) problems.push('两边对正常样例结论不一致')
  if (nBad.code !== 0 && pBad.code === 0) problems.push('两边对篡改样例结论不一致')
}

if (problems.length) {
  for (const p of problems) console.error(`✗ ${p}`)
  console.error('\n✗ 对外签名口径在「自家实现」与「独立实现」之间已分叉')
  process.exit(1)
}
console.log(`✓ 双实现交叉一致：正常样例都判有效、篡改样例都判无效${py ? `（python: ${py}）` : '（python 缺失，已跳过独立实现）'}`)
