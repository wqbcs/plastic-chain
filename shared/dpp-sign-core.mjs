// 对外可验签名的**共用内核**（ADR-032）—— 浏览器与 Node 同吃这一份。
//
// 为什么单独抽出来：签名/验签的载荷口径只能有一处定义。此前 Node 侧写一份、
// 前端再抄一份，任何一次「顺手改字段」都会让两侧漂移，症状是「签了却验不过」，
// 而且查起来极难（本轮已经踩过一次 publicOf 两侧不一致）。
// 这里只放**零依赖、无平台 API**的纯算法：JCS 规范化、长度框定、base64url、
// 裸公钥包 SPKI。哈希与签名由调用方各自的 crypto 提供
// （Node: node:crypto；浏览器: WebCrypto subtle），算法输入完全一致。
//
// 载荷口径：signing_payload = sha256( frame(JCS(公证字段)) || frame(signed_at) || frame(kid) )
// frame 为 8 字节大端长度前缀。ADR 原文写三段直接拼接，落地改为长度框定：
// JCS 文本的尾字节可能是 `}`、`"`、数字，与时间戳直接相连会产生歧义
// （换一个 signed_at 就能拼出同一串字节），签名就不再绑定时间点。

/** 算法标识：自描述，不用版本号猜 */
export const SIG_ALGO = 'ED25519-JCS-V1'

/** JWKS 地址（相对 API 根）：公钥可长期缓存，私钥永不外露 */
export const JWKS_PATH = '/open/.well-known/dpp-keys.json'

/** Ed25519 裸公钥（32 字节）包成 SPKI DER 的固定前缀 */
export const ED25519_SPKI_PREFIX_HEX = '302a300506032b6570032100'

/**
 * 参与对外签名的字段集合 —— **唯一定义处**。
 *
 * 签名侧与验签侧必须用同一个函数。删掉的是内部印章字段：
 * seal_hash / algo 属于 HMAC 层，payload_hash 由链维护，都是「平台自证」字段，
 * 对外签名不该把手伸进去（否则等于让第三方替平台的内部簿记背书）。
 */
const DISPLAY_SUFFIX = '_display'

export function signableFields(view) {
  const out = { ...view }
  delete out.seal_hash
  delete out.algo
  delete out.payload_hash
  // lang 是响应元信息（这份 JSON 被翻成了哪种语言），不是护照内容。
  delete out.lang
  // 展示层字段（*_display）不参与签名：它们是翻译/排版产物，不是数据承诺。
  //
  // 为什么要删：同一份护照在中文页和英文页若得到两份不同签名，第三方做跨语言
  // 比对时会把「正常的本地化」判成「内容被改过」——那不是严谨，是制造假警报。
  // 承诺的是数字与主体（192.40kg、兰工坪校区东门回收点），不是它此刻被翻成了哪种语言。
  for (const k of Object.keys(out)) {
    if (k.endsWith(DISPLAY_SUFFIX)) delete out[k]
  }
  return out
}

/**
 * RFC 8785 (JCS) 规范化。
 *
 * 为什么自己写而不是引包：这里只对「护照公开字段」这一种形状的普通 JSON 做规范化，
 * 需要的是 RFC 8785 里最核心的三条 —— 对象键按 UTF-16 code unit 排序、
 * 字符串按 JSON 转义、数字用 ECMAScript Number::toString。
 * 三十行能写清，也避免给体验站工具链加一个只为演示存在的依赖。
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

const encoder = new TextEncoder()

/** 8 字节大端长度前缀 + UTF-8 正文 */
export function frameBytes(text) {
  const body = encoder.encode(String(text))
  const out = new Uint8Array(8 + body.length)
  // 用 BigInt 写 64 位：护照字段量级，高 32 位恒为 0，但口径按 64 位写死
  const view = new DataView(out.buffer)
  view.setBigUint64(0, BigInt(body.length), false)
  out.set(body, 8)
  return out
}

export function concatBytes(list) {
  const total = list.reduce((n, b) => n + b.length, 0)
  const out = new Uint8Array(total)
  let at = 0
  for (const b of list) {
    out.set(b, at)
    at += b.length
  }
  return out
}

/**
 * 待摘要的签名字节（**未做哈希**）。
 * 调用方各自 sha256 后送给 Ed25519：
 *   Node  → createHash('sha256').update(msg).digest()
 *   浏览器 → await subtle.digest('SHA-256', msg)
 * 两侧得到同样的 32 字节，签名才可比。
 */
export function signingMessageBytes(publicFields, signedAt, kid) {
  return concatBytes([frameBytes(jcs(publicFields)), frameBytes(signedAt), frameBytes(kid)])
}

/** base64url → Uint8Array */
export function b64urlDecode(str) {
  const s = String(str == null ? '' : str).replace(/-/g, '+').replace(/_/g, '/')
  const pad = s.length % 4 === 0 ? '' : '='.repeat(4 - (s.length % 4))
  const bin = atob(s + pad)
  const out = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i += 1) out[i] = bin.charCodeAt(i)
  return out
}

/** Uint8Array → base64url（无填充） */
export function b64urlEncode(bytes) {
  let bin = ''
  for (let i = 0; i < bytes.length; i += 1) bin += String.fromCharCode(bytes[i])
  return btoa(bin).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

/** 32 字节裸公钥 → SPKI DER（供 WebCrypto importKey('spki') 用） */
export function rawToSpki(raw) {
  const prefix = new Uint8Array(ED25519_SPKI_PREFIX_HEX.match(/.{2}/g).map((h) => parseInt(h, 16)))
  return concatBytes([prefix, raw])
}
