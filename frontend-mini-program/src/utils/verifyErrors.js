/**
 * M 端核销失败的原因归因。
 *
 * 为什么需要：核销失败此前一律 toast「核销失败，请重试」，回收员拿不到任何可执行信息。
 * 而失败原因是三种完全不同的现场处置：
 *   - 4006 码过期 → 用户自己能在「投递记录」里重新生成，回收员只需告诉他去点一下；
 *   - 4007 已核销 → 这单已经算过了，再扫是在重复记账，要拦住而不是让他换一台机器试；
 *   - 4008 码不存在/已作废 → 用户出示的是旧码（可能刚续期换了新码）。
 * 后端已经把这三个业务码（errcode 4006/4007/4008）写进响应的 code 字段，
 * 前端只需把它翻译成一句现场能照着做的事。
 */

/** 后端业务码（backend/pkg/errcode）。 */
export const VERIFY_ERR_EXPIRED = 4006
export const VERIFY_ERR_ALREADY = 4007
export const VERIFY_ERR_INVALID = 4008

/** 未登录 / 登录已过期（后端鉴权中间件 401 信封里的业务码）。 */
export const VERIFY_ERR_SESSION = 40101

/**
 * 账号已不再绑定任何回收点（403，errcode.ForbiddenAccess=2007）。
 * 后台解除绑定 / 改绑之后，旧令牌在本有效期里本来还能通行，
 * 现在被 RequireVerifierBinding 中间件拦下——这类失败不是「码有问题」，
 * 让回收员去问用户换码只会白跑一趟，必须直接指向运营。
 */
export const VERIFY_ERR_FORBIDDEN = 2007

/**
 * 从请求异常里取出业务码；拿不到就返回 0（当作未知失败，不猜原因）。
 * 兼容 wx.request 与 fetch 两条传输层：两者都挂在 error.response.data.code。
 */
export function verifyErrorCode(err) {
  const code = err && err.response && err.response.data && err.response.data.code
  const n = Number(code)
  return Number.isFinite(n) ? n : 0
}

/**
 * 把异常映射成 i18n key。未知失败保留原来的通用文案，不硬编一个新原因——
 * 编错了会让回收员对用户说错话。
 */
export function verifyFailureKey(err, fallback = 'verifyScan.verify_invalid') {
  const code = verifyErrorCode(err)
  if (code === VERIFY_ERR_EXPIRED) return 'verifyScan.err_expired'
  if (code === VERIFY_ERR_ALREADY) return 'verifyScan.err_already'
  if (code === VERIFY_ERR_INVALID) return 'verifyScan.err_invalid'
  if (code === VERIFY_ERR_SESSION) return 'verifyScan.err_session'
  if (code === VERIFY_ERR_FORBIDDEN) return 'verifyScan.err_forbidden'
  return fallback
}

/**
 * 这次失败是不是「登录态没了」——页面据此清掉本地会话并把人送回登录页，
 * 而不是留在一个怎么点都失败的核销界面上。
 */
export function isSessionExpired(err) {
  return verifyErrorCode(err) === VERIFY_ERR_SESSION
}
