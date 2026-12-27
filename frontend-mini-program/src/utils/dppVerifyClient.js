// 浏览器端「就地验签」—— ADR-032 承诺的闭环：不必先信任平台，自己算一遍。
//
// 为什么必须有这一步：页面上写着「任何人可离线核验」，但如果页面自己不验，
// 那句话就仍然只是**平台的说法**（和 HMAC 层一样是自证）。这里的做法是：
// 拿 JWKS 公钥 + 页面上的公开字段，在**用户自己的设备**上重算签名载荷并验签，
// 结果只报三种事实 —— 本机验证通过 / 本机验证不通过 / 这台设备不支持验签。
//
// 载荷口径只有一处定义：`shared/dpp-sign-core.mjs`（Node 侧签名也吃这份）。
// 这里只补平台相关的那一半：SHA-256 摘要与 Ed25519 验签走 WebCrypto。
//
// 兼容性红线：WebCrypto 的 Ed25519 在旧 WebView（Chrome < 113）不存在。
// 那种环境必须如实报「本机不支持」而不是「验证通过」—— 本项目最忌的
// 就是界面替一个没人算过的结论盖章。
import {
  SIG_ALGO,
  JWKS_PATH,
  signableFields,
  signingMessageBytes,
  rawToSpki,
  b64urlDecode,
} from '../../../shared/dpp-sign-core.mjs'

/** 本机验签能给出的结论。除 valid 外都不是「通过」。 */
export const LOCAL_SIG_STATUS = {
  VALID: 'valid',
  INVALID: 'invalid',
  NO_SIGNATURE: 'no_signature',
  UNSUPPORTED_ALGO: 'unsupported_algo',
  UNKNOWN_KID: 'unknown_kid',
  BAD_KEY: 'bad_key',
  UNSUPPORTED_ENV: 'unsupported_env',
  FETCH_FAILED: 'fetch_failed',
}

/** 拿到当前环境的 subtle（浏览器 / Node 都是 globalThis.crypto.subtle） */
function getSubtle(env) {
  const c = env && env.crypto
  return c && c.subtle ? c.subtle : null
}

/**
 * 在**本机**验证一份护照的对外签名。不发任何请求，只算。
 *
 * @param {object} view       页面当前持有的护照公开字段（篡改后就是篡改后的值）
 * @param {object} signature  signatures[] 里的一条
 * @param {object} jwks       { keys: [{ kid, x }] }
 * @param {{ subtle?: SubtleCrypto }} opts
 * @returns {Promise<{status: string, detail: string}>}
 */
export async function verifySignatureLocal(view, signature, jwks, opts = {}) {
  // 显式传 subtle（哪怕传 null）就按传入的算：测试要能模拟「这台设备没有 WebCrypto」，
  // 若把 null 当成「没指定」再回落全局，这种环境就永远测不出来，也就永远会冒充通过。
  const subtle = 'subtle' in opts ? opts.subtle : getSubtle(globalThis)
  if (!subtle || typeof subtle.digest !== 'function' || typeof subtle.importKey !== 'function') {
    return { status: LOCAL_SIG_STATUS.UNSUPPORTED_ENV, detail: '当前运行环境没有 WebCrypto，本机无法验签' }
  }
  if (!signature || typeof signature !== 'object') {
    return { status: LOCAL_SIG_STATUS.NO_SIGNATURE, detail: '凭证没有携带对外签名' }
  }
  if (signature.algo !== SIG_ALGO) {
    return { status: LOCAL_SIG_STATUS.UNSUPPORTED_ALGO, detail: `不认识的算法 ${signature.algo}` }
  }
  const keys = jwks && Array.isArray(jwks.keys) ? jwks.keys : []
  const jwk = keys.find((k) => k && k.kid === signature.kid) || null
  if (!jwk) {
    // 缺公钥 ≠ 签名无效：一个是「我手上的公钥不够新」，一个是「有人改了」
    return { status: LOCAL_SIG_STATUS.UNKNOWN_KID, detail: `公钥集里没有 kid=${signature.kid}` }
  }
  const raw = b64urlDecode(jwk.x)
  if (raw.length !== 32) {
    return { status: LOCAL_SIG_STATUS.BAD_KEY, detail: '公钥长度不是 32 字节' }
  }

  // 用**当前页面上的字段**重算载荷：库被改过，这里必然对不上 —— 这正是要的效果。
  const message = signingMessageBytes(signableFields(view || {}), signature.signed_at, signature.kid)
  const digest = new Uint8Array(await subtle.digest('SHA-256', message))

  let key = null
  try {
    key = await subtle.importKey('raw', raw, { name: 'Ed25519' }, false, ['verify'])
  } catch (e) {
    // 少数实现只接受 SPKI：换一种导入方式，而不是直接判失败
    try {
      key = await subtle.importKey('spki', rawToSpki(raw), { name: 'Ed25519' }, false, ['verify'])
    } catch (e2) {
      return { status: LOCAL_SIG_STATUS.UNSUPPORTED_ENV, detail: '这台设备的 WebCrypto 不支持 Ed25519' }
    }
  }

  let ok = false
  try {
    ok = await subtle.verify({ name: 'Ed25519' }, key, b64urlDecode(signature.sig), digest)
  } catch (e) {
    return { status: LOCAL_SIG_STATUS.INVALID, detail: '验签过程出错（签名格式或长度不对）' }
  }
  return ok
    ? { status: LOCAL_SIG_STATUS.VALID, detail: '本机独立验证通过：字段、时间点、签发密钥都对得上' }
    : { status: LOCAL_SIG_STATUS.INVALID, detail: '本机验证不通过：字段 / 时间点 / 密钥至少有一处与签名不符' }
}

/**
 * JWKS 地址：API 根 + core 里的固定路径。
 * 不把 `/api/v1` 写死 —— 体验站是同源 `/api/v1`，开发环境是直连 8080。
 */
export function resolveJwksUrl(base) {
  const b = String(base || import.meta.env.VITE_API_BASE_URL || 'http://localhost:8080/api/v1')
  return `${b.replace(/\/+$/, '')}${JWKS_PATH}`
}

let jwksCache = null

/** 取公钥集（公钥可长期缓存；只有验签失败时才值得强制刷新） */
export async function fetchJwks(opts = {}) {
  if (jwksCache && !opts.force) return jwksCache
  const url = opts.url || resolveJwksUrl(opts.base)
  const res = await fetch(url, {
    credentials: 'omit',
    signal: typeof AbortSignal !== 'undefined' && AbortSignal.timeout ? AbortSignal.timeout(8000) : undefined,
  })
  if (!res.ok) throw new Error(`公钥集取不到（HTTP ${res.status}）`)
  const body = await res.json()
  // 兼容「裸 JWKS」与「信封包一层」两种形状：后端换形状不该让验签悄悄失效
  const keys = Array.isArray(body && body.keys) ? body.keys : body && body.data && Array.isArray(body.data.keys) ? body.data.keys : []
  jwksCache = { keys }
  return jwksCache
}

/** 测试用：清掉模块级缓存 */
export function __clearJwksCache() {
  jwksCache = null
}
