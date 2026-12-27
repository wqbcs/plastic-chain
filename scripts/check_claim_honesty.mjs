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
//   R3  页面 / 组件模板里不得**写死**这类宣称（注释除外）——
//       文案必须走词条，写死在模板里的那句不受 R1 约束，也就永远漏网
//
// 用法：
//   node scripts/check_claim_honesty.mjs              正常校验
//   node scripts/check_claim_honesty.mjs --self-test  负向自检
// =============================================================================
import { readFileSync, readdirSync, statSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const HERE = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(HERE, '..')
const MSG_DIR = path.join(ROOT, 'frontend-mini-program', 'src', 'locale', 'messages')
const LANGS = ['zh-CN', 'en-US', 'ja-JP', 'ko-KR']

// 只看「值」里是否在宣称公链
const RE_CLAIM = /链上存证|上链存证|区块链存证|On-?Chain|온체인|チェーン上|公链存证/i
// R3 的措辞范围更大：用户看到会当作承诺或资质的说法
const RE_TEMPLATE_CLAIM =
  /不可篡改|无法篡改|区块链|上链存证|银行级|国家级|国际认证|零信任|永久保存|永不丢失|绝对安全|行业首创|全球首个/i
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

// 把注释剔掉后再数命中次数：注释里讨论「早年写过不可篡改」是允许的
function countTemplateClaims(source) {
  let s = source.replace(/<!--[\s\S]*?-->/g, '')
  s = s.replace(/^\s*\/\/.*$/gm, '')
  s = s.replace(/\/\*[\s\S]*?\*\//g, '')
  const m = s.match(new RegExp(RE_TEMPLATE_CLAIM.source, 'gi'))
  return m ? m.length : 0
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

function walkVue(dir, acc = []) {
  let items = []
  try {
    items = readdirSync(dir)
  } catch {
    return acc
  }
  for (const name of items) {
    if (name === 'node_modules' || name === '__tests__') continue
    const full = path.join(dir, name)
    let st = null
    try {
      st = statSync(full)
    } catch {
      continue
    }
    if (st.isDirectory()) walkVue(full, acc)
    else if (name.endsWith('.vue')) acc.push(full)
  }
  return acc
}

function checkTemplates() {
  const problems = []
  const dirs = [
    path.join(ROOT, 'frontend-mini-program', 'src', 'pages'),
    path.join(ROOT, 'frontend-mini-program', 'src', 'components'),
    path.join(ROOT, 'frontend-mini-component', 'src', 'views'),
    path.join(ROOT, 'frontend-mini-component', 'src', 'components'),
  ]
  for (const file of dirs.flatMap((d) => walkVue(d))) {
    const hits = countTemplateClaims(readFileSync(file, 'utf8'))
    if (hits > 0) {
      problems.push({ rule: 'R3', msg: `${path.relative(ROOT, file)} 模板里写死了 ${hits} 处夸大宣称（应走词条并去掉）` })
    }
  }
  return problems
}

function selfTest() {
  const cases = [
    ['负向：链上存证', "      on_chain: '链上存证',", 1],
    ['负向：On-Chain', "      on_chain: 'On-Chain',", 1],
    ['负向：韩文 온체인', "      on_chain: '온체인 저장',", 1],
    ['正例：明说内部哈希链', "      on_chain: '内部哈希链摘要',", 0],
    ['正例：说明句里提到公链但否定它', "      on_chain_hint: '平台内部哈希链，不含公链 / 第三方共识',", 0],
  ]
  let bad = 0
  for (const [name, src, want] of cases) {
    const hits = parseEntries(src).filter((e) => RE_CLAIM.test(e.value)).length
    const ok = hits === want
    if (!ok) bad += 1
    console.log(`${ok ? '✓' : '✗'} ${name}（期望 ${want}，实际 ${hits}）`)
  }

  // R3：模板里写死的要被抓到，注释里讨论的要放过
  const tplCases = [
    ['负向：模板写死「数据不可篡改」', '<van-cell title="数据不可篡改"></van-cell>', 1],
    ['负向：模板写死「区块链存证，永久保存」', '  <p>区块链存证，永久保存</p>', 2],
    ['正例：模板只引用词条', `  <van-cell :title="$t('certificate.on_chain')"></van-cell>`, 0],
    ['正例：HTML 注释里讨论不算', '<!-- 早前这里写的是「不可篡改」，已收紧口径 -->', 0],
    ['正例：JS 单行注释不算', '  // 不能吹「不可篡改」', 0],
  ]
  for (const [name, src, want] of tplCases) {
    const hits = countTemplateClaims(src)
    const ok = hits === want
    if (!ok) bad += 1
    console.log(`${ok ? '✓' : '✗'} ${name}（期望 ${want}，实际 ${hits}）`)
  }

  if (bad) {
    console.error(`\n✗ 自检失败 ${bad} 例`)
    process.exit(1)
  }
  console.log('\n✓ 自检通过：能抓到「宣称上链 / 写死夸大措辞」，也放过「明确否认」与注释讨论')
}

if (process.argv.includes('--self-test')) {
  selfTest()
} else {
  const problems = [...LANGS.flatMap(checkFile), ...checkTemplates()]
  if (problems.length === 0) {
    console.log('✓ 四语词条与页面模板都没有「替架构吹牛」的措辞，摘要旁都挂着「内部哈希链」说明')
  } else {
    for (const p of problems) console.error(`✗ [${p.rule}] ${p.msg}`)
    console.error(`\n✗ 共 ${problems.length} 处：界面不能替架构吹牛`)
    process.exit(1)
  }
}
