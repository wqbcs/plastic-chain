#!/usr/bin/env node
// =============================================================================
// 塑链 · 离线验签工具（ADR-032 验收标准）
// -----------------------------------------------------------------------------
// 只给两样东西：一份护照 JSON、一份公钥集 JSON。
// 不访问任何接口、不读数据库、不需要网络 —— 断网也能得出结论。
//
// 这正是这一层的意义：平台的 HMAC 印章要求「问平台」，
// 而对外签名让监管 / 品牌方 / 回收商 / 消费者拿公钥就能自己核，
// 不必先相信平台。
//
// 用法：
//   node tools/verify-offline.mjs --passport passport.json --jwks jwks.json
//   node tools/verify-offline.mjs --passport p.json   # 公钥集默认从 tools/dpp-demo-key.json 生成
//
// 输出：签名有效 → exit 0；签名无效 / 无法验证 → exit 1（CI 可用它做断言）
// 退出码区分「错」与「缺」：只影响人读的 reason，退出码统一 1，避免把
// 「公钥不够新」误当成「凭证伪造成功」。
// =============================================================================
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { buildJwks, signableFields, verifyOffline } from './dpp-sign.mjs'

const HERE = dirname(fileURLToPath(import.meta.url))

function arg(name) {
  const hit = process.argv.find((a) => a.startsWith(`--${name}=`))
  return hit ? hit.slice(name.length + 3) : null
}

function readJson(p) {
  return JSON.parse(readFileSync(p, 'utf8'))
}

/**
 * 从「护照 JSON」里取出用于验签的公开字段。
 *
 * 兼容三种常见形状：
 *   1. { dpp: {...}, signatures: [...] }            —— 接口 data 原样
 *   2. { data: { dpp: {...}, signatures: [...] } }  —— 整个信封
 *   3. { dpp: {...}, signature: {...} }             —— 单签
 * 只认公开字段（payload_hash / seal_hash 等内部字段不参与对外签名，
 * 它们属于 HMAC 层）。
 */
function pickPassportAndSig(json) {
  let body = json
  if (body && body.data && typeof body.data === 'object') body = body.data
  const dpp = (body && body.dpp) || (json && json.dpp) || null
  const sigs = (body && body.signatures) || (json && json.signatures) || null
  const sig = Array.isArray(sigs) && sigs.length ? sigs[0] : body && body.signature ? body.signature : null
  if (!dpp) return { dpp: null, sig }
  // 参与签名的字段口径只认 dpp-sign.signableFields —— 两侧各写一份就会漂，
  // 漂的结果是「签名无效」而载荷明明没动过。
  return { dpp, publicFields: signableFields(dpp), sig }
}

const passportPath = arg('passport')
if (process.argv.includes('--selftest')) {
  // 自检：不碰网络，只用内存里的样例与真签名，把五条契约钉死。
  // 这些断言就是 ADR-032「验收标准」的机器可执行版本。
  const { signPassport, buildJwks, verifyOffline, signableFields } = await import('./dpp-sign.mjs')
  const sample = {
    batch_no: 'SL2026PET001',
    product_name: '再生 PET 切片（rPET）',
    material_type: 'PET',
    input_kg: 1200,
    recycled_content_pct: 85.5,
    carbon_footprint_kg: 192.4,
    status: 'certified',
    geo_scope: 'CN-GS-LZ',
  }
  const jwks = buildJwks()
  const sig = signPassport(signableFields(sample), '2026-12-27T00:00:00Z')
  const cases = [
    ['正常态：签名有效', verifyOffline(signableFields(sample), sig, jwks).valid === true],
    [
      '改一个字节（碳足迹 192.4 → 192.5）：必须无效',
      verifyOffline(signableFields({ ...sample, carbon_footprint_kg: 192.5 }), sig, jwks).valid === false,
    ],
    [
      '改 signed_at：必须无效（签名要绑定时间点）',
      verifyOffline(signableFields(sample), { ...sig, signed_at: '2026-12-28T00:00:00Z' }, jwks).valid === false,
    ],
    [
      '换 kid：判「无法验证」而非「有效」',
      verifyOffline(signableFields(sample), { ...sig, kid: 'nope' }, jwks).reason === 'unknown_kid',
    ],
    [
      '键顺序变、内容没变：仍然有效（这就是 JCS 的意义）',
      (() => {
        const reordered = { geo_scope: sample.geo_scope, status: sample.status, product_name: sample.product_name, batch_no: sample.batch_no, material_type: sample.material_type, carbon_footprint_kg: sample.carbon_footprint_kg, recycled_content_pct: sample.recycled_content_pct, input_kg: sample.input_kg }
        return verifyOffline(signableFields(reordered), sig, jwks).valid === true
      })(),
    ],
    ['没有签名：判 no_signature 而不是「有效」', verifyOffline(signableFields(sample), null, jwks).reason === 'no_signature'],
    [
      '算法不认识：判 unsupported_algo',
      verifyOffline(signableFields(sample), { ...sig, algo: 'RSA-PKCS1-V1_5' }, jwks).reason === 'unsupported_algo',
    ],
  ]
  let fail = 0
  for (const [name, pass] of cases) {
    console.log(`${pass ? '✓' : '✗'} ${name}`)
    if (!pass) fail++
  }
  if (fail) {
    console.error(`\n✗ 离线验签契约失败 ${fail} 项`)
    process.exit(1)
  }
  console.log(`\n✓ 离线验签契约 ${cases.length}/${cases.length} 通过（全程不访问任何接口）`)
  process.exit(0)
}

if (!passportPath) {
  console.error('用法：node tools/verify-offline.mjs --passport=<护照JSON> [--jwks=<公钥集JSON>]')
  console.error('      node tools/verify-offline.mjs --selftest')
  process.exit(2)
}
const jwksPath = arg('jwks')
const jwks = jwksPath ? readJson(jwksPath) : buildJwks()

let parsed
try {
  parsed = readJson(passportPath)
} catch (e) {
  console.error(`✗ 读不了护照文件 ${passportPath}：${e.message}`)
  process.exit(2)
}

const { dpp, publicFields, sig } = pickPassportAndSig(parsed)
if (!dpp) {
  console.error('✗ 文件里没有 passport（dp 未找到）：需要 { dpp: {...}, signatures: [...] } 形状')
  process.exit(2)
}

const result = verifyOffline(publicFields, sig, jwks)
console.log(`批次：${dpp.batch_no || '(未知)'}`)
console.log(`算法：${sig && sig.algo ? sig.algo : '(未携带签名)'}  kid=${sig && sig.kid ? sig.kid : '-'}`)
console.log(`时间点：${sig && sig.signed_at ? sig.signed_at : '-'}`)
if (result.valid) {
  console.log(`✓ ${result.detail}`)
  process.exit(0)
}
console.error(`✗ ${result.detail}（reason=${result.reason}）`)
process.exit(1)
