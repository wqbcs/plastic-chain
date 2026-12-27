/**
 * 公共核验（不需要账号）的判定逻辑。
 *
 * 抽成纯函数的原因：这是「可信」这一侧唯一对外的判断，
 * 三态（有效 / 被改动 / 查不到）出错比样式出错严重得多 —— 把 invalid 说成 unknown，
 * 等于替一次篡改打掩护。
 */

/** 批次号归一：去空格、转大写。扫码枪与手输会带来尾随空格。 */
export function normalizeBatch(raw) {
  return String(raw == null ? '' : raw).trim().toUpperCase()
}

/**
 * 把 /dpp/:batch/verify 的响应翻成三态。
 * @returns {'valid'|'invalid'|'unknown'}
 *
 * 只认服务端明确给出的三态字段；字段缺失一律算 unknown，
 * 不能因为「没有 false」就当成真 —— 这正是空数据掩盖错误的翻版。
 */
export function probeVerdict(result) {
  if (!result || typeof result !== 'object') return 'unknown'
  const seal = result.seal_valid
  const content = result.content_valid
  // 必须显式是布尔真，任一为 false 或缺失都判无效/未知。
  if (seal === true && content === true) return 'valid'
  if (seal === false || content === false) return 'invalid'
  return 'unknown'
}

/** 结果摘要：给页面显示用的两个布尔值，缺失按 null 表示「服务端没说」。 */
export function probeDetail(result) {
  if (!result || typeof result !== 'object') return null
  return {
    seal: typeof result.seal_valid === 'boolean' ? result.seal_valid : null,
    content: typeof result.content_valid === 'boolean' ? result.content_valid : null,
    algo: typeof result.seal_algo === 'string' ? result.seal_algo : '',
    batch: result.dpp && typeof result.dpp === 'object' ? String(result.dpp.batch_no || '') : '',
  }
}

/**
 * 用户扫进来/输进来的是哪一类码。
 *
 * 两套编码不同源：溯源码 `SL-LZ-…` 说的是一件料的流向（生产者、时间线），
 * 批次号 `SL2026…` 说的是一次生产的护照。拿溯源码去打批次号接口只会 404，
 * 用户看到的却是「查不到」—— 分不清是自己输错还是这批料有问题，
 * 而这正是核验环节最不该出现的含糊。所以先分类，再去问对应的接口。
 *
 * @returns {'trace'|'batch'|''} 空串表示没有输入
 */
export function classifyScanInput(raw) {
  const code = normalizeBatch(raw)
  if (!code) return ''
  // 溯源码的形状是 SL-LZ-<年>-<序号>；只要带 -LZ- 段落就按溯源处理。
  if (/^SL-LZ(-|$)/.test(code)) return 'trace'
  return 'batch'
}

/**
 * 对外签名（ADR-032）的状态。
 *
 * 这一层回答的问题和 HMAC 层完全不同：
 *   HMAC 印章  → 「库内有没有被改」，验证必须问平台；
 *   对外签名   → 「这份内容确实是该签发方在此刻签的」，任何人拿公钥就能离线核。
 *
 * 页面这里**只陈述事实**：带没带签名、算法是什么、kid 是谁、公钥在哪。
 * 「本机验一遍」交给 dppVerifyClient（WebCrypto）；这里不预先替它下结论，
 * 因为旧 WebView 未必支持 Ed25519，一旦某个机型上静默失败，
 * 就会出现「页面盖了绿章但没人验过」，那比不显示更坏。
 *
 * @returns {{present: boolean, state: string, algo: string, kid: string, signedAt: string, publicKeyUrl: string, signature: object|null}}
 */

/** 后端给的签名层结论；字段缺失就是空串（调用方按「没说」处理，不当成没事）。 */
function stateOf(result) {
  if (!result || typeof result !== 'object') return ''
  return typeof result.signature_state === 'string' ? result.signature_state : ''
}

export function signatureState(result) {
  // state 原样搬后端给的结论，不做二次解释：'valid' / 'invalid' / 'absent' /
  // 'not_configured' / 'unknown_kid'。没有它，「平台压根没启用签名」和「这份记录
  // 签发在双签上线前」会被同一句话盖住 —— 前者是部署缺口，后者是历史事实，
  // 同一句文案等于替部署缺口打掩护。
  const empty = { present: false, algo: '', kid: '', signedAt: '', publicKeyUrl: '', signature: null, state: stateOf(result) }
  if (!result || typeof result !== 'object') return empty
  const list = result.signatures
  if (!Array.isArray(list) || list.length === 0) return empty
  const sig = list.find((s) => s && typeof s === 'object' && typeof s.sig === 'string' && s.sig.trim())
  if (!sig) return empty
  return {
    state: stateOf(result),
    present: true,
    algo: typeof sig.algo === 'string' ? sig.algo : '',
    kid: typeof sig.kid === 'string' ? sig.kid : '',
    signedAt: typeof sig.signed_at === 'string' ? sig.signed_at : '',
    publicKeyUrl: typeof sig.public_key_url === 'string' ? sig.public_key_url : '',
    signature: sig,
  }
}

/**
 * 从 `/source/:code` 的响应里取「这个溯源码指向哪一批」。
 *
 * 字段位置以真实响应为准：批次号在**顶层** `data.batch_no`（溯源页的状态条就是读它），
 * 不在 producer 里 —— 早前我按直觉写成 `producer.batch_no`，页面直接落到
 * 「这个溯源码没有关联批次」，当场被数据证伪。这里按顶层优先、producer 兜底的顺序取，
 * 后端哪天把字段挪进 producer 也不会悄悄断掉。
 *
 * 取不到就返回空串：没有批次号就无从核验，不能让调用方拿溯源码去凑。
 */
export function batchFromTrace(sourceData) {
  if (!sourceData || typeof sourceData !== 'object') return ''
  const top = sourceData.batch_no
  if (typeof top === 'string' && top.trim()) return top.trim()
  const producer = sourceData.producer
  if (producer && typeof producer === 'object') {
    const inner = producer.batch_no
    if (typeof inner === 'string' && inner.trim()) return inner.trim()
  }
  return ''
}
