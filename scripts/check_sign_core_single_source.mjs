#!/usr/bin/env node
// =============================================================================
// 塑链 · 对外签名「单一内核」门禁
// -----------------------------------------------------------------------------
// 这个门禁治的是「同一套载荷口径被抄成两份」这一类静默故障。
//
//   已发生过的形态：签名侧删 3 个字段、验签侧删 2 个字段 → 端到端判「签名无效」，
//   而两边各自的单测都绿。这种错最难查：没人报错，只有一个 false。
//
// 现在的约定：载荷口径只允许定义在 `shared/dpp-sign-core.mjs` 一处，
// Node（tools/dpp-sign.mjs）与浏览器（src/utils/dppVerifyClient.js）都从那里引入。
//
// 四条规则：
//   R1  shared/dpp-sign-core.mjs 存在，且导出 signableFields / jcs / signingMessageBytes
//   R2  除 shared 外，不得出现「再写一份 JCS 或再删一遍内部印章字段」的实现
//   R3  tools/dpp-sign.mjs 必须从 shared 引入（而不是自带一份）
//   R4  src/utils/dppVerifyClient.js 必须从 shared 引入
//
// 豁免：注释行；`delete out.seal_hash` 这类语句若与 shared 同名但只是**读取**字段的不算
//       （本门禁只认「定义」形态：function jcs( / const signableFields = / delete <x>.seal_hash）。
//
// 用法：
//   node scripts/check_sign_core_single_source.mjs              正常校验
//   node scripts/check_sign_core_single_source.mjs --self-test   负向自检
// =============================================================================
import { readFileSync, readdirSync, statSync, existsSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const HERE = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(HERE, '..')
const CORE = path.join(ROOT, 'shared', 'dpp-sign-core.mjs')
const NODE_SIGN = path.join(ROOT, 'tools', 'dpp-sign.mjs')
const WEB_VERIFY = path.join(ROOT, 'frontend-mini-program', 'src', 'utils', 'dppVerifyClient.js')

const SCAN = [path.join(ROOT, 'tools'), path.join(ROOT, 'frontend-mini-program', 'src')]
const EXEMPT_FILES = new Set([CORE])

// 「在本文件里又定义了一份」的形态
const RE_JCS_DEF = /\bfunction\s+jcs\s*\(/
const RE_FIELDS_DEF = /\b(?:function\s+signableFields\s*\(|(?:const|let|var)\s+signableFields\s*=)/
const RE_STRIP_DEF = /\bdelete\s+\w+\.(?:seal_hash|payload_hash)\b/

function isComment(line) {
  const s = line.trim()
  return s.startsWith('//') || s.startsWith('*') || s.startsWith('/*') || s.startsWith('#')
}

function walk(dir, out = []) {
  if (!existsSync(dir)) return out
  for (const name of readdirSync(dir)) {
    if (name === 'node_modules' || name === 'dist' || name === '.git') continue
    const p = path.join(dir, name)
    const st = statSafe(p)
    if (!st) continue
    if (st.isDirectory()) walk(p, out)
    else if (/\.(mjs|js|ts|vue)$/.test(name)) out.push(p)
  }
  return out
}

function statSafe(p) {
  try {
    return statSync(p)
  } catch {
    return null
  }
}

function rel(p) {
  return path.relative(ROOT, p).split(path.sep).join('/')
}

/** 单文件判定：返回违规行数组（供自检复用） */
export function scanSource(source, filePath) {
  const hits = []
  if (EXEMPT_FILES.has(path.resolve(filePath))) return hits
  const lines = source.split(/\r?\n/)
  lines.forEach((line, i) => {
    if (isComment(line)) return
    if (RE_JCS_DEF.test(line)) hits.push({ file: filePath, line: i + 1, rule: 'R2', text: line.trim() })
    else if (RE_FIELDS_DEF.test(line)) hits.push({ file: filePath, line: i + 1, rule: 'R2', text: line.trim() })
    else if (RE_STRIP_DEF.test(line)) hits.push({ file: filePath, line: i + 1, rule: 'R2', text: line.trim() })
  })
  return hits
}

function check() {
  const problems = []

  // R1：内核必须存在且导出三件套
  if (!existsSync(CORE)) {
    problems.push({ rule: 'R1', msg: `缺少单一内核 ${rel(CORE)}` })
  } else {
    const src = readFileSync(CORE, 'utf8')
    for (const name of ['signableFields', 'jcs', 'signingMessageBytes']) {
      if (!new RegExp(`export\\s+(?:function|const)\\s+${name}\\b`).test(src)) {
        problems.push({ rule: 'R1', msg: `内核未导出 ${name}（口径缺失会让别人去别处抄）` })
      }
    }
  }

  // R2：别处不得再写一份
  for (const dir of SCAN) {
    for (const file of walk(dir)) {
      const hits = scanSource(readFileSync(file, 'utf8'), file)
      for (const h of hits) problems.push({ rule: h.rule, msg: `${rel(file)}:${h.line} 又定义了一份载荷口径 → ${h.text}` })
    }
  }

  // R3 / R4：两端必须从内核引入
  for (const [file, rule] of [
    [NODE_SIGN, 'R3'],
    [WEB_VERIFY, 'R4'],
  ]) {
    if (!existsSync(file)) {
      problems.push({ rule, msg: `缺少 ${rel(file)}` })
      continue
    }
    const src = readFileSync(file, 'utf8')
    if (!/from\s+['"][^'"]*dpp-sign-core\.mjs['"]/.test(src)) {
      problems.push({ rule, msg: `${rel(file)} 没有从 shared/dpp-sign-core.mjs 引入（不许自带一份）` })
    }
  }
  return problems
}

function selfTest() {
  const cases = [
    ['负向：本地又写一份 jcs', 'export function jcs(value) { return "" }', 1],
    ['负向：本地又定义 signableFields', 'const signableFields = (v) => v', 1],
    ['负向：本地又删一遍内部印章字段', 'delete out.seal_hash', 1],
    ['豁免：注释里提到', '// 这里曾经 function jcs(value) 过', 0],
    ['正例：只是读取字段', 'const h = view.seal_hash', 0],
    ['正例：从内核引入', "import { signableFields } from '../shared/dpp-sign-core.mjs'", 0],
  ]
  let bad = 0
  for (const [name, src, want] of cases) {
    const got = scanSource(src, path.join(ROOT, 'fake', 'x.js')).length
    const ok = got === want
    if (!ok) bad += 1
    console.log(`${ok ? '✓' : '✗'} ${name}（期望 ${want}，实际 ${got}）`)
  }
  if (bad) {
    console.error(`\n✗ 自检失败 ${bad} 例`)
    process.exit(1)
  }
  console.log('\n✓ 自检通过：门禁能抓到「再抄一份」，也不会把读取字段误判成定义')
}

if (process.argv.includes('--self-test')) {
  selfTest()
} else {
  const problems = check()
  if (problems.length === 0) {
    console.log('✓ 对外签名载荷口径仍是单一来源（shared/dpp-sign-core.mjs），两端都从它引入')
  } else {
    for (const p of problems) console.error(`✗ [${p.rule}] ${p.msg}`)
    console.error(`\n✗ 共 ${problems.length} 处违规：载荷口径一旦分叉，「签了却验不过」会静默复发`)
    process.exit(1)
  }
}
