#!/usr/bin/env node
// =============================================================================
// 塑链 · C 端失败文案门禁
// -----------------------------------------------------------------------------
// 这个门禁治的是「界面把开发者的底层错误原文甩给用户」这一类静默故障：
//
//   旧写法：catch (e) { error.value = e.message || t('xxx.load_failed') }
//   后果：  接口一挂，页面上写的是 `request failed` / `Network Error`。
//           用户看到英文，第一反应是「我是不是输错了」，于是反复改批次号、
//           重输密码；而真实原因是服务根本没起来。归因错了，时间就白花了。
//
//   新写法：catch (e) { error.value = userFacingError(e, t, 'xxx.load_failed') }
//   后端给的中文业务消息（「批次号格式不对」）可以原样用，但要经过
//   isUserFacingMessage() 判一次；英文原文一律不直传。
//
// 本门禁三条规则：
//   R1  禁止 `e.message ||` / `err?.message ||` 这类「直传 + 兜底」写法
//   R2  禁止把 e/err/error 的 message 直接塞进模板插值（{{ err.message }}）
//   R3  使用 userFacingError / isUserFacingMessage 的文件必须真的从 utils/apiFailure 引入
//
// 豁免：注释行、`response.data.message`（后端业务消息，需 isUserFacingMessage 判过）、
//       同一行里已经出现 isUserFacingMessage / userFacingError 的写法。
//
// 用法：
//   node scripts/check_failure_copy.mjs              正常校验
//   node scripts/check_failure_copy.mjs --self-test  负向自检
// =============================================================================
import { readFileSync, readdirSync, mkdtempSync, writeFileSync, rmSync, statSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const HERE = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(HERE, '..')
const DEFAULT_SRC = path.join(ROOT, 'frontend-mini-program', 'src')

// 只扫「页面与组件」这两个会直接出现在用户眼前的层；工具与 api 层允许出现底层 message。
const SCAN_DIRS = ['pages', 'components']

const RE_DIRECT = /\b(?:e|err|error|ex)\s*\??\.\s*message\s*\|\|/
const RE_TEMPLATE = /\{\{[^}]*\b(?:e|err|error|ex)\s*\??\.\s*message\b[^}]*\}\}/

function isComment(line) {
  const s = line.trim()
  return s.startsWith('//') || s.startsWith('*') || s.startsWith('/*')
}

function isExempt(line) {
  // 已经走了统一归因层，或判过「是不是给用户看的中文」
  if (/userFacingError|isUserFacingMessage/.test(line)) return true
  // 后端业务消息（response.data.message / env.message）已被显式判定过，交给调用点
  if (/response\s*&&\s*response\.data\s*&&\s*[^|]*\.message/.test(line)) return true
  return false
}

function walk(dir, out = []) {
  let entries = []
  try {
    entries = readdirSync(dir)
  } catch {
    return out
  }
  for (const name of entries) {
    const p = path.join(dir, name)
    const st = statSafe(p)
    if (!st) continue
    if (st.isDirectory()) walk(p, out)
    else if (/\.(vue|js|ts)$/.test(name)) out.push(p)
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

function stripComments(src) {
  // R3 属于「有没有真的引入」，注释里提到 userFacingError( 不算用了
  return src
    .split(/\r?\n/)
    .filter((l) => !isComment(l))
    .join('\n')
}

function scanFile(p, base) {
  const src = readFileSync(p, 'utf8')
  const rel = path.relative(base, p).replace(/\\/g, '/')
  const findings = []
  const lines = src.split(/\r?\n/)
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]
    if (isComment(line)) continue
    if (RE_DIRECT.test(line) && !isExempt(line)) {
      findings.push({ file: rel, line: i + 1, rule: 'R1', text: line.trim() })
    }
    if (RE_TEMPLATE.test(line)) {
      findings.push({ file: rel, line: i + 1, rule: 'R2', text: line.trim() })
    }
  }
  // R3：用了归因层却没引入（多半是复制粘贴漏了 import，构建不会报错，运行到 catch 就炸）
  const code = stripComments(src)
  if (/userFacingError\(/.test(code) && !/userFacingError[^)]*\}\s*from\s*'@\/utils\/apiFailure'/.test(code)) {
    findings.push({ file: rel, line: 0, rule: 'R3', text: '用了 userFacingError 但没从 @/utils/apiFailure 引入' })
  }
  if (
    /isUserFacingMessage\(/.test(code) &&
    !/isUserFacingMessage[^}]*\}\s*from\s*'@\/utils\/apiFailure'/.test(code)
  ) {
    findings.push({ file: rel, line: 0, rule: 'R3', text: '用了 isUserFacingMessage 但没从 @/utils/apiFailure 引入' })
  }
  return findings
}

function scanRoots(roots, base = DEFAULT_SRC) {
  const findings = []
  let files = 0
  for (const dir of roots) {
    for (const p of walk(dir)) {
      files++
      findings.push(...scanFile(p, base))
    }
  }
  return { files, findings }
}

function selfTest() {
  const dir = mkdtempSync(path.join(tmpdir(), 'sl-failure-copy-'))
  const good = [
    `<script setup>`,
    `import { userFacingError, isUserFacingMessage } from '@/utils/apiFailure'`,
    `const t = (k) => k`,
    `async function load() {`,
    `  try { await x() } catch (e) {`,
    `    error.value = userFacingError(e, t, 'x.load_failed')`,
    `  }`,
    `}`,
    `const bizMsg = '批次号格式不对'`,
    `const ok = isUserFacingMessage(bizMsg) ? bizMsg : t('x.fail')`,
    `// 旧写法 error.value = e.message || t('x.fail') 已废弃`,
    `</script>`,
  ].join('\n')
  const bad1 = `<script setup>\nimport { t } from 'x'\nasync function load(){ try {} catch (e) { error.value = e.message || t('x.load_failed') } }\n</script>\n`
  const bad2 = `<template>\n<p>{{ err.message }}</p>\n</template>\n`
  const bad3 = `<script setup>\nconst x = userFacingError(e, t, 'k')\n</script>\n`

  writeFileSync(path.join(dir, 'Good.vue'), good)
  writeFileSync(path.join(dir, 'BadDirect.vue'), bad1)
  writeFileSync(path.join(dir, 'BadTemplate.vue'), bad2)
  writeFileSync(path.join(dir, 'BadNoImport.vue'), bad3)

  const { findings } = scanRoots([dir], dir)
  const hit = (file, rule) => findings.some((x) => x.file === file && x.rule === rule)
  const cases = [
    ['Good.vue 不报红', !findings.some((x) => x.file === 'Good.vue')],
    ['BadDirect.vue 命中 R1', hit('BadDirect.vue', 'R1')],
    ['BadTemplate.vue 命中 R2', hit('BadTemplate.vue', 'R2')],
    ['BadNoImport.vue 命中 R3', hit('BadNoImport.vue', 'R3')],
  ]
  rmSync(dir, { recursive: true, force: true })

  let fail = 0
  for (const [name, pass] of cases) {
    if (pass) console.log(`  ✓ ${name}`)
    else {
      console.error(`  ✗ ${name}`)
      fail++
    }
  }
  if (fail) {
    console.error(`\n✗ 自检失败 ${fail} 项 —— 门禁口径坏了，结论不可信`)
    process.exit(1)
  }
  console.log(`✓ 自检通过（${cases.length}/${cases.length}）`)
}

if (process.argv.includes('--self-test')) {
  selfTest()
} else {
  const roots = SCAN_DIRS.map((d) => path.join(DEFAULT_SRC, d))
  const { files, findings } = scanRoots(roots)
  if (findings.length) {
    console.error(`✗ ${findings.length} 处仍把底层错误原文当用户文案（共扫 ${files} 个文件）：`)
    for (const f of findings) console.error(`    [${f.rule}] ${f.file}:${f.line}  ${f.text}`)
    console.error('    改法：error.value = userFacingError(e, t, \'<自己的兜底键>\')，见 src/utils/apiFailure.js')
    process.exit(1)
  }
  console.log(`✓ C 端 ${files} 个页面/组件：失败文案都走统一归因，不直传英文原文`)
}
