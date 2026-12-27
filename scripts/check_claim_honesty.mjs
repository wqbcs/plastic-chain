#!/usr/bin/env node
// =============================================================================
// 塑链 · 宣称诚实性门禁（是否存在「界面替架构吹牛」的文案）
// -----------------------------------------------------------------------------
// 治的是这一类：
//   证书页把平台内部哈希链的摘要标成「链上存证 / On-Chain」，
//   用户看到会以为有公链、有第三方共识、不可篡改在替这页背书。
//   本项目没有链 —— 这句话本身就是「界面说假话」，比缺个功能更伤可信。
//
// 规则：
//   R1  四语词条里不得出现「链上存证 / 上链 / On-Chain / 온체인 / チェーン上」这类
//       暗示公链的措辞（键名 on_chain 不算，只看**值**）
//   R2  必须存在 `certificate.on_chain_hint`，且四语都非空 ——
//       摘要旁边那句「平台内部哈希链，不含公链 / 第三方共识」不能被人顺手删掉
//
// 用法：
//   node scripts/check_claim_honesty.mjs              正常校验
//   node scripts/check_claim_honesty.mjs --self-test  负向自检
// =============================================================================
import { readFileSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const HERE = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(HERE, '..')
const MSG_DIR = path.join(ROOT, 'frontend-mini-program', 'src', 'locale', 'messages')
const LANGS = ['zh-CN', 'en-US', 'ja-JP', 'ko-KR']

// 只看「值」里是否在宣称公链
const RE_CLAIM = /链上存证|上链存证|区块链存证|On-?Chain|온체인|チェーン上|公链存证/i
const REQUIRE_KEY = 'on_chain_hint'

function parseEntries(source) {
  // 形如 `      key: '值',` —— 只取单引号字面量，足够覆盖本项目词条风格
  const out = []
  const lines = source.split(/\r?\n/)
  lines.forEach((line, i) => {
    const s = line.trim()
    if (s.startsWith('//') || s.startsWith('*')) return
    const m = s.match(/^([A-Za-z0-9_]+)\s*:\s*'([\s\S]*)'\s*,?$/)
    if (m) out.push({ key: m[1], value: m[2], line: i + 1 })
  })
  return out
}

function checkFile(lang) {
  const p = path.join(MSG_DIR, `${lang}.js`)
  let src = ''
  try {
    src = readFileSync(p, 'utf8')
  } catch {
    return [{ rule: 'R0', msg: `读不到 ${lang}.js` }]
  }
  const problems = []
  const entries = parseEntries(src)
  for (const e of entries) {
    if (RE_CLAIM.test(e.value)) {
      problems.push({ rule: 'R1', msg: `${lang}.js:${e.line} 「${e.key}」在宣称上链 → ${e.value}` })
    }
  }
  const hint = entries.find((e) => e.key === REQUIRE_KEY)
  if (!hint || !hint.value.trim()) {
    problems.push({ rule: 'R2', msg: `${lang}.js 缺少或留空了 ${REQUIRE_KEY}（摘要旁必须说明这不是公链）` })
  }
  return problems
}

function selfTest() {
  const cases = [
    ['负向：链上存证', "      on_chain: '链上存证',", 1, 0],
    ['负向：On-Chain', "      on_chain: 'On-Chain',", 1, 0],
    ['负向：韩文 온체인', "      on_chain: '온체인 저장',", 1, 0],
    ['正例：明说内部哈希链', "      on_chain: '内部哈希链摘要',", 0, 0],
    ['正例：说明句里提到公链但否定它', "      on_chain_hint: '平台内部哈希链，不含公链 / 第三方共识',", 0, 0],
  ]
  let bad = 0
  for (const [name, src, wantClaim, _x] of cases) {
    const hits = parseEntries(src).filter((e) => RE_CLAIM.test(e.value)).length
    const ok = hits === wantClaim
    if (!ok) bad += 1
    console.log(`${ok ? '✓' : '✗'} ${name}（期望 ${wantClaim}，实际 ${hits}）`)
  }
  // 说明句本身含「公链」两字，但它是**否定式**：这里要确认它不会被 R1 误判成违规。
  const hintLine = "      on_chain_hint: '平台内部的防篡改哈希链，不含公链 / 第三方共识',"
  const hintHit = parseEntries(hintLine).filter((e) => RE_CLAIM.test(e.value)).length
  // 否定句里出现「公链」是可以的（它不是宣称公链存证），只要不出现「链上存证/On-Chain」
  const okHint = hintHit === 0
  if (!okHint) bad += 1
  console.log(`${okHint ? '✓' : '✗'} 正例：否定式说明不被误判（期望 0，实际 ${hintHit}）`)
  if (bad) {
    console.error(`\n✗ 自检失败 ${bad} 例`)
    process.exit(1)
  }
  console.log('\n✓ 自检通过：能抓到「宣称上链」，也放过「明确否认公链」的说明')
}

if (process.argv.includes('--self-test')) {
  selfTest()
} else {
  const problems = LANGS.flatMap(checkFile)
  if (problems.length === 0) {
    console.log('✓ 四语词条里没有「宣称上链」的措辞，且摘要旁都挂着「内部哈希链」说明')
  } else {
    for (const p of problems) console.error(`✗ [${p.rule}] ${p.msg}`)
    console.error(`\n✗ 共 ${problems.length} 处：界面不能替架构吹牛`)
    process.exit(1)
  }
}
