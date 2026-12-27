#!/usr/bin/env node
// =============================================================================
// 塑链 · 验签口径一致性门禁（Go ⇄ Node）
// -----------------------------------------------------------------------------
// 治的是这一类：仓库里现在有四份独立实现验同一份签名 ——
//   tools/dpp-sign.mjs（Node）、shared/dpp-sign-core.mjs 的两端（浏览器 WebCrypto）、
//   docs/verify/verify_without_our_code.py（纯标准库 Python）、
//   backend/pkg/dppsig（Go）。
// Python 那份已有 check_independent_verifier 守着；Go 这份没有。
//
// 缺守门的后果很具体：后端一旦把 JCS 的数字格式或键序改成本地习惯的写法，
// 它自己签自己验仍然全绿（因为签与验用同一份实现），只有第三方会开始验不过。
// 那时症状是「用户说验证失败」，而我们的测试一条都不红。
//
// 本门禁的做法：让 Go 去验 **Node 签出来的那两份 fixture**。
//   passport-sample.json          → 必须验过（说明两侧逐字节一致）
//   passport-sample-tampered.json → 必须验不过（说明不是恒真）
//
// 没装 Go 的环境（比如只跑前端的机器）跳过，不阻塞；CI 里 Go 一定在。
//
// 用法：
//   node scripts/check_go_verifier_parity.mjs              正常校验
//   node scripts/check_go_verifier_parity.mjs --self-test  判定逻辑自检
// =============================================================================
import { execFileSync } from 'node:child_process'
import { spawnSync } from 'node:child_process'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const HERE = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(HERE, '..')
const BACKEND = path.join(ROOT, 'backend')

const TARGET_TESTS = 'TestFixtureSignatureVerifies|TestTamperedFixtureFails'

// judge 把「一次 go test 的结果」翻译成门禁结论。
// 拆出来是为了能自检：否则这段判定只能靠「真的跑一遍 Go」来验，
// 而门禁本身出错时恰恰最容易被当成「工具坏了」而不是「代码坏了」。
export function judge(code, stdout, stderr = '') {
  const out = `${stdout}\n${stderr}`
  if (code === null) {
    // go 不在 PATH：这是「验不了」，不是「验过了」
    return { ok: true, skipped: true, reason: 'go 不在 PATH，跳过（CI 里会跑）' }
  }
  if (code !== 0 || /\bFAIL\b/.test(out)) {
    return {
      ok: false,
      skipped: false,
      reason: 'Go 验不过 Node 签出的 fixture —— 两侧口径已漂移（JCS 数字格式 / 键序 / 长度框定 / 字段集合）',
    }
  }
  if (!/^ok\s/m.test(out)) {
    return { ok: false, skipped: false, reason: 'go test 没有输出 ok 行，无法确认真的跑过（可能被 -run 过滤空了）' }
  }
  return { ok: true, skipped: false, reason: 'Go 与 Node 在同两份 fixture 上同结论' }
}

function selfTest() {
  const cases = [
    ['正例：go 全绿', 0, 'ok  \tgithub.com/plastic-chain/backend/pkg/dppsig\t1.2s', '', true, false],
    ['负向：FAIL 行', 0, '--- FAIL: TestTamperedFixtureFails\nFAIL', '', false, false],
    ['负向：退出码非 0', 1, '', 'build failed', false, false],
    ['负向：被过滤空了（没有 ok 行）', 0, 'no tests to run', '', false, false],
    ['跳过：go 不可用', null, '', '', true, true],
  ]
  let bad = 0
  for (const [name, code, out, err, wantOk, wantSkip] of cases) {
    const got = judge(code, out, err)
    const ok = got.ok === wantOk && got.skipped === wantSkip
    if (!ok) bad += 1
    console.log(`${ok ? '✓' : '✗'} ${name}（期望 ok=${wantOk} skip=${wantSkip}，实际 ok=${got.ok} skip=${got.skipped}）`)
  }
  if (bad) {
    console.error(`\n✗ 自检失败 ${bad} 例`)
    process.exit(1)
  }
  console.log('\n✓ 自检通过：能区分「验过了」「验不过」「没验成（跳过）」')
}

function run() {
  // 先探一下 go 在不在，避免把「没装 Go」误判成「验签失败」
  const probe = spawnSync('go', ['version'], { encoding: 'utf8' })
  if (probe.error || probe.status !== 0) {
    const r = judge(null, '')
    console.log(`- 跳过：${r.reason}`)
    return
  }
  let stdout = ''
  let stderr = ''
  let code = 0
  try {
    stdout = execFileSync('go', ['test', './pkg/dppsig/', '-run', TARGET_TESTS, '-count=1', '-v'], {
      cwd: BACKEND,
      encoding: 'utf8',
      timeout: 180000,
    })
  } catch (e) {
    code = typeof e.status === 'number' ? e.status : 1
    stdout = String(e.stdout || '')
    stderr = String(e.stderr || e.message || '')
  }
  const r = judge(code, stdout, stderr)
  if (r.ok) {
    console.log(`✓ ${r.reason}`)
    return
  }
  console.error(`✗ ${r.reason}`)
  console.error(`\n--- go test 输出 ---\n${stdout}${stderr}`)
  process.exit(1)
}

if (process.argv.includes('--self-test')) {
  selfTest()
} else {
  run()
}
