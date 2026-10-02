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
