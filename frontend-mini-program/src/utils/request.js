import api from '@/api'

/**
 * OP-2 统一请求封装：离线检测 + 失败自动重试（指数退避），并暴露回调驱动
 * ErrorState / OfflineTip / RetryButton 四态组件（docs/R12-third-wave-ARCHITECTURE.md §6.9）。
 * 复用既有 @/api 的 token 注入与 401 单飞刷新逻辑，不重复造轮子。
 */

function isOffline() {
  if (typeof navigator !== 'undefined' && typeof navigator.onLine === 'boolean') {
    return !navigator.onLine
  }
  return false
}

function isNetworkError(error) {
  return !error || !error.response || error.response.status === 0
}

/**
 * 这次失败值得再试一次吗？
 *
 * 只有「过一会儿可能就好」的失败才重试：请求没走通（无 response / status 0）、5xx、408、429。
 * 4xx 是**确定的结论**（404 查无此条、401 刷新后仍失效、422 参数不对），重试只是把
 * 「几乎立刻的结论」拖成三秒假加载 —— 用户盯着一个不会变的结果，还得再点一次「重试」。
 * 这个区别在护照页上很直观：未知批次本该立刻说「未找到护照数据」。
 */
function isRetryable(error) {
  if (isNetworkError(error)) return true
  const status = error.response.status
  return status >= 500 || status === 408 || status === 429
}

/**
 * 带重试与离线检测的请求。
 * @param {object} options 与 @/api.request 相同的 { url, method, data, params, header }
 * @param {object} opts { retries, retryDelay, onOffline, onError }
 * @returns {Promise<object>} 响应信封 { code, message, data }
 */
export async function requestWithRetry(options, opts = {}) {
  const { retries = 2, retryDelay = 800, onOffline, onError } = opts

  const failOffline = () => {
    const e = new Error('offline')
    e.offline = true
    if (typeof onOffline === 'function') onOffline()
    return e
  }

  if (isOffline()) {
    const e = failOffline()
    if (typeof onError === 'function') onError(e)
    throw e
  }

  let lastErr
  for (let attempt = 0; attempt <= retries; attempt++) {
    try {
      return await api.request(options)
    } catch (err) {
      lastErr = err
      if (isOffline()) {
        const e = failOffline()
        if (typeof onError === 'function') onError(e)
        throw e
      }
      if (attempt < retries) {
        if (!isRetryable(err)) break
        await new Promise((r) => setTimeout(r, retryDelay * (attempt + 1)))
        continue
      }
    }
  }
  if (typeof onError === 'function') onError(lastErr)
  throw lastErr
}

export function getOfflineState() {
  return isOffline()
}

export default { requestWithRetry, getOfflineState }
