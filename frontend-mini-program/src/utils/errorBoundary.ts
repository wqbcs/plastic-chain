/**
 * errorBoundary.ts - 全局错误捕获与轻量错误边界（小程序 / Web 通用）
 *
 * 设计目标（来自 docs/OPEN_SOURCE_RESEARCH.md §3 小程序错误边界）：
 *   - 局部 JS 异常不应导致整页白屏，需分层兜底、可恢复。
 *   - `captureError`：统一记录错误上下文（页面栈 / 设备信息），并在配置了
 *     AI 推理上报端点时（VITE_ERROR_REPORT_URL）低风险 POST 轻量载荷，
 *     任何异常都不会向上抛出。
 *   - `useErrorBoundary`：组合式封装，将「数据请求 + 渲染」包裹在
 *     try/catch 中，暴露 error / loading / hasError，失败时返回 null，
 *     并通过 reset 重新执行，实现可恢复的错误边界。
 */

import { ref, type Ref } from 'vue'

/** 采集设备信息（小程序优先，Web 回退 navigator）；返回结构异构，统一以 unknown 暴露。 */
export function getDeviceInfo(): unknown {
  if (typeof wx !== 'undefined' && wx && typeof wx.getDeviceInfo === 'function') {
    try {
      return wx.getDeviceInfo()
    } catch (e) {
      /* noop */
    }
  }
  if (typeof navigator !== 'undefined') {
    return {
      userAgent: navigator.userAgent,
      platform: navigator.platform || '',
      language: navigator.language || '',
      screen: typeof screen !== 'undefined' ? `${screen.width}x${screen.height}` : ''
    }
  }
  return {}
}

/** 当前页面栈（小程序为路由栈，Web 为 location.pathname） */
export function getPageStack(): string {
  if (typeof wx !== 'undefined' && wx && typeof wx.getCurrentPages === 'function') {
    try {
      return (wx.getCurrentPages() || []).map((p: any) => p.route).join(' -> ')
    } catch (e) {
      return ''
    }
  }
  if (typeof location !== 'undefined') {
    return location.pathname + location.search
  }
  return ''
}

/** 低风险提示：仅当配置了端点才上报，失败静默 */
function reportToInference(payload: ErrorPayload): void {
  let endpoint: string | null = null
  try {
    endpoint =
      (typeof import.meta !== 'undefined' && import.meta.env && import.meta.env.VITE_ERROR_REPORT_URL) || null
  } catch (e) {
    endpoint = null
  }
  if (!endpoint) return

  try {
    const body = JSON.stringify(payload)
    if (typeof wx !== 'undefined' && wx && typeof wx.request === 'function') {
      wx.request({ url: endpoint, method: 'POST', data: payload })
    } else if (typeof fetch !== 'undefined') {
      fetch(endpoint, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body
      }).catch(() => {})
    }
  } catch (e) {
    // 上报失败绝不影响主流程
  }
}

/** 结构化错误载荷 */
export interface ErrorPayload {
  message: string
  stack: string
  context: Record<string, unknown>
  device: unknown
  time: string
}

/** 从 unknown 错误中安全提取 message */
function extractMessage(error: unknown): string {
  if (error instanceof Error) return error.message
  return String(error)
}

/** 从 unknown 错误中安全提取 stack */
function extractStack(error: unknown): string {
  if (error instanceof Error) return error.stack || ''
  return ''
}

/**
 * 统一错误捕获：记录日志并返回结构化载荷
 * @param error 错误对象或消息
 * @param context 附加上下文（page / phase / info 等）
 * @returns 结构化错误载荷
 */
export function captureError(error: unknown, context: Record<string, unknown> = {}): ErrorPayload {
  const payload: ErrorPayload = {
    message: extractMessage(error),
    stack: extractStack(error),
    context: { ...context, pageStack: getPageStack() },
    device: getDeviceInfo(),
    time: new Date().toISOString()
  }
  // 本地日志（便于远程诊断）
  // eslint-disable-next-line no-console
  console.error('[ErrorBoundary] 捕获到异常:', payload.message, payload)
  reportToInference(payload)
  return payload
}

/** 错误边界组合式返回值 */
export interface ErrorBoundaryReturn {
  error: Ref<unknown>
  loading: Ref<boolean>
  hasError: Ref<boolean>
  run: (fn: () => Promise<unknown>, ctx?: Record<string, unknown>) => Promise<unknown>
  reset: () => void
  clearError: () => void
}

/** useErrorBoundary 选项 */
export interface UseErrorBoundaryOptions {
  onError?: (err: unknown) => void
  onReset?: () => void
}

/**
 * 轻量错误边界组合式封装
 * @param options.onError 出错回调
 * @param options.onReset 重置回调（重试前）
 */
export function useErrorBoundary(options: UseErrorBoundaryOptions = {}): ErrorBoundaryReturn {
  const error = ref<unknown>(null)
  const loading = ref(false)
  const hasError = ref(false)
  const onError = typeof options.onError === 'function' ? options.onError : () => {}
  const onReset = typeof options.onReset === 'function' ? options.onReset : () => {}

  function clearError(): void {
    error.value = null
    hasError.value = false
  }

  function reset(): void {
    clearError()
    onReset()
  }

  /**
   * 包裹异步执行；成功返回结果，失败写入 error 并返回 null（不抛出）
   * @param fn 异步函数
   * @param ctx 错误上下文
   * @returns 执行结果或 null
   */
  async function run(fn: () => Promise<unknown>, ctx: Record<string, unknown> = {}): Promise<unknown> {
    if (typeof fn !== 'function') return null
    clearError()
    loading.value = true
    try {
      const result = await fn()
      loading.value = false
      return result
    } catch (err) {
      loading.value = false
      error.value = err
      hasError.value = true
      captureError(err, { ...ctx, phase: ctx.phase || 'run' })
      onError(err)
      return null
    }
  }

  return { error, loading, hasError, run, reset, clearError }
}

export default { captureError, useErrorBoundary, getDeviceInfo, getPageStack }
