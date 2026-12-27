/**
 * 把一次请求失败翻译成「用户能据以行动」的类别，并挡掉开发者看的英文原文。
 *
 * 为什么需要这一层：请求层抛出的 message 是 `request failed` / `Network Error`
 * 这类给开发者看的字眼。直接把它塞进给别人看的错误态，会让人以为是自己输错了，
 * 而真实原因通常是服务没起来 —— 归因错了，用户就会把时间花在改批次号、重输密码上。
 *
 * 四个类别的分界（这个顺序不能乱）：
 *   offline      本机断网（api 层监听到 offline 事件时打的标记）
 *   unreachable  请求根本没走通（status 0：端口没人听 / DNS 挂了 / 跨域被挡）
 *   notFound     确实没有这条记录（404）
 *   unavailable  服务端出事（5xx）
 *   failed       其它（保留后端的中文业务消息，例如「批次号格式不对」）
 */

export function failureKind(e) {
  if (!e) return 'failed'
  if (e.offline) return 'offline'
  const raw = e.status != null ? e.status : e.response && e.response.status != null ? e.response.status : null
  if (raw === 0) return 'unreachable'
  if (raw === 404) return 'notFound'
  if (raw >= 500) return 'unavailable'
  if (raw != null) return 'failed'
  // 没有任何状态码时：axios 里「请求压根没出去」会带 request 却没有 response；
  // fetch 直接抛 TypeError('Failed to fetch' / Safari 的 'Load failed')，同样说明请求没到服务端。
  // 只认这几种固定字眼，**不按 TypeError 通判** —— 否则代码 bug（'x.y is not a function'）
  // 会被说成「连不上网络」，把开发者的锅甩给用户的网。
  if (e.code === 'ERR_NETWORK') return 'unreachable'
  if (e.request && !e.response) return 'unreachable'
  if (/failed to fetch|fetch failed|load failed|network ?error/i.test(String(e.message || ''))) {
    return 'unreachable'
  }
  return 'failed'
}

/** 只认中文（含中日韩统一表意文字）的消息当作用户文案；英文原文一律不直传。 */
export function isUserFacingMessage(msg) {
  return typeof msg === 'string' && /[\u4e00-\u9fa5]/.test(msg)
}

/**
 * 取一条可以直接展示的失败文案。
 * @param {unknown} e      请求层抛出的异常
 * @param {(k: string) => string} t  i18n 翻译函数
 * @param {string} fallbackKey  归不到上面三类时用的键（各页面自己的语境，例如 mapNearby.load_failed）
 * @param {{notFound?: string, unavailable?: string}} keys  页面想用自己的措辞覆盖默认键
 *        （护照页 404 想说「未找到护照数据」，比通用的「没有找到这条记录」更具体）
 */
export function userFacingError(e, t, fallbackKey, keys = {}) {
  const kind = failureKind(e)
  if (kind === 'offline') return t('common.network_offline')
  if (kind === 'unreachable') return t('common.unreachable')
  if (kind === 'notFound') return t(keys.notFound || 'common.not_found')
  if (kind === 'unavailable') return t(keys.unavailable || 'common.unavailable')
  const msg = e && e.message
  return isUserFacingMessage(msg) ? msg : t(fallbackKey)
}
