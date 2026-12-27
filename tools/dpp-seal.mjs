// 数字产品护照（DPP）的印章计算：与后端 backend/pkg/certseal 字节级一致。
//
// 为什么要在仓库里带这份实现：体验站（tools/demo-server.mjs）要演示「扫批号 → 看到
// 链上完整性校验通过 / 被篡改」，如果那里把 seal_valid 写死成 true，演示就退化成
// 一张假绿截图 —— 而「看起来可信但其实是假的」正是这个产品最不能出的问题
// （后端 batch_passport_handler.go 的 VerifyDPP 注释里已经因为同类问题立过规矩：
// 永不复现字面量 true）。
//
// 所以这里真算：payload_hash = sha256(canonical envelope)，
// seal = HMAC-SHA256(key, frame(algo, seq, prev_seal, cert_no, payload_hash))，
// 每个字段前置 8 字节大端长度做帧分隔（防字段边界碰撞）。验证时重算一遍再比对。
//
// 明确边界：这里只有 HMAC 层与内容完整性。eIDAS 高级电子封印需要真实 RSA 证书与
// 私钥，演示环境不做，verify 一律返回 eidas_status='absent' —— 诚实地表示「未应用」，
// 而不是伪造一个「验证通过」。
import { createHash, createHmac } from 'node:crypto'

/** 与 Go 侧 certseal.AlgoHMACChainV1 同值 */
export const ALGO = 'HMAC-SHA256-CHAIN-V1'

/**
 * 演示用固定密钥。真实部署的 CERT_SEAL_KEY 在环境变量里，且不进仓库。
 * 这份常量只服务体验站：它让演示里的印章是**真算出来**的，只是密钥是公开的。
 * 页面上 seal_algo 会显示 ALGO，文档里也写明密钥是演示密钥 —— 不冒充生产强度。
 */
export const DEMO_KEY = 'sl-demo-seal-key-please-use-env-in-production-32b'

/** 与 Go 侧 sha256Hex 一致：小写十六进制 */
export function sha256Hex(data) {
  return createHash('sha256').update(data, 'utf8').digest('hex')
}

/**
 * canonical envelope —— 字段顺序与 Go 侧 buildEnvelope 的 struct 顺序逐字对应，
 * 空字符串与 0 按 omitempty 语义省略。顺序错一个字段，印章就与后端对不上，
 * 所以这个函数不允许「顺手重排」。
 */
export function buildEnvelope(p) {
  const out = {
    batch_no: p.batch_no,
    product_name: p.product_name,
    material_type: p.material_type,
    input_kg: p.input_kg,
    output_kg: p.output_kg,
    recycled_content_pct: p.recycled_content_pct,
    carbon_footprint_kg: p.carbon_footprint_kg,
    status: p.status,
  }
  const optStr = [
    ['boundary', 'boundary'],
    ['standard_version', 'standard_version'],
    ['pcr_reference', 'pcr_reference'],
    ['uncertainty_note', 'uncertainty_note'],
    ['cutoff_note', 'cutoff_note'],
    ['allocation_method', 'allocation_method'],
    ['primary_data_pct', 'primary_data_pct'],
    ['temporal_scope', 'temporal_scope'],
    ['geo_scope', 'geo_scope'],
    ['biogenic_carbon_kg', 'biogenic_carbon_kg'],
  ]
  for (const [key] of optStr) {
    const v = p[key]
    if (v === undefined || v === null || v === '' || v === 0) continue
    out[key] = v
  }
  return JSON.stringify(out)
}

function appendField(parts, buf) {
  const len = Buffer.alloc(8)
  len.writeBigUInt64BE(BigInt(buf.length))
  parts.push(len, buf)
}

/** 与 Go 侧 certseal.frame 一致：algo / seq / prev_seal / cert_no / payload_hash */
export function frame({ algo, seq, prevSeal, certNo, payloadHash }) {
  const parts = []
  appendField(parts, Buffer.from(algo, 'utf8'))
  const seqBuf = Buffer.alloc(8)
  seqBuf.writeBigUInt64BE(BigInt(seq))
  appendField(parts, seqBuf)
  appendField(parts, Buffer.from(prevSeal, 'utf8'))
  appendField(parts, Buffer.from(certNo, 'utf8'))
  appendField(parts, Buffer.from(payloadHash, 'utf8'))
  return Buffer.concat(parts)
}

/** DPP 印章：Go 侧 Seal(certseal.Input{PayloadHash}) 的等价实现（Seq=0、无链头） */
export function sealPassport(payloadHash, key = DEMO_KEY, algo = ALGO) {
  const mac = createHmac('sha256', Buffer.from(key, 'utf8'))
  mac.update(frame({ algo, seq: 0, prevSeal: '', certNo: '', payloadHash }))
  return mac.digest('hex')
}

/** 由护照原始记录算出 payload_hash 与 seal，返回可直接对外展示的视图字段 */
export function sealRecord(p, key = DEMO_KEY, algo = ALGO) {
  const payloadHash = sha256Hex(buildEnvelope(p))
  return { payload_hash: payloadHash, seal_hash: sealPassport(payloadHash, key, algo), algo }
}
