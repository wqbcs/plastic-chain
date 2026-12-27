// 对外可验证签名（Ed25519 over JCS）—— ADR-032 的体验站落地实现。
//
// 为什么要多这一层：现有 HMAC 链回答的是「库内有没有被改」，密钥在服务端，
// 第三方核一个批次只能调平台接口再选择相信返回值 —— 平台说自己没问题，是自证。
// 这一层把「某时刻这份护照确实是该签发方签的」变成任何人拿公钥就能离线验的事实。
//
// 与 HMAC 层的关系：不替代。链只能库内按写入顺序递推，签名可以随凭证带走。
// 算法自描述（algo 字段），不靠版本号猜。
//
// 载荷口径（ADR-032「载荷与格式」）：
//   signing_payload = sha256( frame(JCS(公证字段)) || frame(signed_at) || frame(kid) )
// frame 是 8 字节大端长度前缀（与 certseal.frame 同一套惯例）。
// ADR 里写的是三段直接拼接；这里落地为长度框定，原因是 JCS 文本的尾字节不可控
// （可能是 `}`、`"`、数字），与时间戳直接相连会产生歧义：
// 换个 signed_at 就能拼出同一串字节，签名就不再绑定时间。
import { createHash, createPrivateKey, createPublicKey, sign as edSign, verify as edVerify } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const HERE = dirname(fileURLToPath(import.meta.url))

/** 算法标识：自描述，不用版本号猜 */
export const SIG_ALGO = 'ED25519-JCS-V1'

/** JWKS 地址（相对 API 根）：公钥可长期缓存，私钥永不外露 */
export const JWKS_PATH = '/open/.well-known/dpp-keys.json'

/**
 * 参与对外签名的字段集合 —— **唯一定义处**。
 *
 * 签名侧与验签侧必须用同一个函数：两边各写一份「删哪些字段」，
 * 迟早一边删三个、一边删两个，结果就是「签名无效」，而且极难查
 * （本轮就踩过：签名删了 algo，验签没删，端到端直接判无效）。
 * 删掉的是内部印章字段：seal_hash / algo 属于 HMAC 层，payload_hash 由链维护。
 */
export function signableFields(view) {
  const out = { ...view }
  delete out.seal_hash
  delete out.algo
  delete out.payload_hash
  return out
}

/**
 * RFC 8785 (JCS) 规范化。
 *
 * 为什么自己写而不是引包：这里只对「护照公开字段」这一种形状的普通 JSON 做规范化，
 * 需要的是 RFC 8785 里最核心的三条 —— 对象键按 UTF-16 code unit 排序、
 * 字符串按 JSON 转义、数字用 ECMAScript Number::toString。三十行能写清，
 * 也避免给体验站工具链加一个只为演示存在的依赖。
 */
export function jcs(value) {
  if (value === null) return 'null'
  const t = typeof value
  if (t === 'boolean') return value ? 'true' : 'false'
  if (t === 'number') {
    if (!Number.isFinite(value)) throw new Error('JCS: 不支持 NaN / Infinity')
    // ECMAScript Number::toString 就是 JSON.stringify 对数字的输出（含 -0 → 0）
    return Object.is(value, -0) ? '0' : JSON.stringify(value)
  }
  if (t === 'string') return JSON.stringify(value)
  if (Array.isArray(value)) return `[${value.map((v) => (v === undefined ? 'null' : jcs(v))).join(',')}]`
  if (t === 'object') {
    const keys = Object.keys(value)
      .filter((k) => value[k] !== undefined)
      // RFC 8785：按 UTF-16 code unit 排序（不是 localeCompare，也不看语言环境）
      .sort((a, b) => (a < b ? -1 : a > b ? 1 : 0))
    return `{${keys.map((k) => `${JSON.stringify(k)}:${jcs(value[k])}`).join(',')}}`
  }
  throw new Error(`JCS: 不支持的类型 ${t}`)
}

function frame(text) {
  const buf = Buffer.from(text, 'utf8')
  const len = Buffer.alloc(8)
  len.writeBigUInt64BE(BigInt(buf.length))
  return Buffer.concat([len, buf])
}

/** 签名载荷 = sha256(frame(JCS(公证字段)) || frame(signed_at) || frame(kid)) */
export function signingPayload(publicFields, signedAt, kid) {
  const buf = Buffer.concat([frame(jcs(publicFields)), frame(signedAt), frame(kid)])
  return createHash('sha256').update(buf).digest()
}

/** 读演示密钥（体验站专用；生产走 KMS/HSM） */
export function loadDemoKey(file = join(HERE, 'dpp-demo-key.json')) {
  const raw = JSON.parse(readFileSync(file, 'utf8'))
  const privateKey = createPrivateKey({
    key: Buffer.from(raw.private_key_pkcs8_b64, 'base64'),
    format: 'der',
    type: 'pkcs8',
  })
  const publicRaw = Buffer.from(raw.public_key_raw_b64url, 'base64url')
  // 32 字节裸公钥包成 SPKI，交给 node 校验用
  const prefix = Buffer.from('302a300506032b6570032100', 'hex')
  const publicKey = createPublicKey({ key: Buffer.concat([prefix, publicRaw]), format: 'der', type: 'spki' })
  return {
    kid: raw.kid,
    alg: raw.alg,
    notBefore: raw.not_before,
    notAfter: raw.not_after,
    privateKey,
    publicKey,
    publicRaw,
  }
}

/**
 * 对护照公开字段签名，返回 ADR 规定的 signatures 条目。
 * @param {object} publicFields  对外可见的护照字段（不含 payload_hash 等内部字段）
 * @param {string} signedAt      ISO-8601 时间点，签名对它也生效
 */
export function signPassport(publicFields, signedAt, key = loadDemoKey()) {
  const payload = signingPayload(publicFields, signedAt, key.kid)
  const sig = edSign(null, payload, key.privateKey)
  return {
    algo: SIG_ALGO,
    kid: key.kid,
    signed_at: signedAt,
    sig: sig.toString('base64url'),
    public_key_url: JWKS_PATH,
  }
}

/**
 * 离线验签：只给护照公开字段 + 签名条目 + 公钥，不访问任何接口。
 *
 * 返回 { valid, reason }。reason 区分「真的错了」和「缺东西」：
 * 缺 kid 的公钥不等于签名无效，而是**无法验证** —— 这两件事在用户那儿完全不同
 * （一个是「有人改了」，一个是「我手上的公钥不够新」）。
 */
export function verifyOffline(publicFields, signature, jwks) {
  if (!signature || typeof signature !== 'object') return { valid: false, reason: 'no_signature', detail: '凭证没有携带对外签名' }
  if (signature.algo !== SIG_ALGO) return { valid: false, reason: 'unsupported_algo', detail: `不认识的算法 ${signature.algo}` }
  const keys = (jwks && Array.isArray(jwks.keys) ? jwks.keys : []).filter((k) => k && k.kid === signature.kid)
  const jwk = keys[0]
  if (!jwk) {
    return { valid: false, reason: 'unknown_kid', detail: `公钥集里没有 kid=${signature.kid}，无法验证（不等于签名无效）` }
  }
  const rawPub = Buffer.from(String(jwk.x || ''), 'base64url')
  if (rawPub.length !== 32) return { valid: false, reason: 'bad_key', detail: '公钥长度不是 32 字节' }
  const publicKey = createPublicKey({
    key: Buffer.concat([Buffer.from('302a300506032b6570032100', 'hex'), rawPub]),
    format: 'der',
    type: 'spki',
  })
  const payload = signingPayload(publicFields, signature.signed_at, signature.kid)
  const ok = edVerify(null, payload, publicKey, Buffer.from(String(signature.sig || ''), 'base64url'))
  return ok ? { valid: true, reason: 'ok', detail: '签名有效' } : { valid: false, reason: 'bad_signature', detail: '签名无效（载荷 / 时间点 / kid 至少有一处被改过）' }
}

/** 打包 JWKS（JWK 格式，OKP / Ed25519） */
export function buildJwks(keys = [loadDemoKey()]) {
  return {
    keys: keys.map((k) => ({
      kty: 'OKP',
      crv: 'Ed25519',
      alg: 'Ed25519',
      kid: k.kid,
      use: 'sig',
      not_before: k.notBefore,
      not_after: k.notAfter,
      x: k.publicRaw.toString('base64url'),
    })),
  }
}
