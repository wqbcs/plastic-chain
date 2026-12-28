/**
 * WebSocket 基址推导 —— 不要在页面里硬编码 `ws://localhost:8080`。
 *
 * 过去 Dashboard.vue / Home.vue 各写了一行
 *   `import.meta.env.VITE_WS_BASE_URL || 'ws://localhost:8080'`
 * 于是带进产物的产物只认识「本机 8080」这一个后端：
 *   1) 体验站（tools/demo-server.mjs，跑在 8114）连不上 8080 之外的东西；
 *   2) 自家 CSP 是 `connect-src 'self' wss: https:` —— **ws:// 明文一律被拦**，
 *      于是大屏页在浏览器里永远进「出错了，请点击重试」，而构建日志一片正常；
 *   3) 将来真正部署（https + 同域反代）时还是往 localhost 打，属于出厂即坏。
 *
 * 口径（优先级从高到低）：
 *   1. 显式 VITE_WS_BASE_URL（逃生口，联调指向别的机器时用）；
 *   2. 由 API 基址推：绝对地址 → 同 host 的 ws/wss；相对地址（同源部署）→ 页面 origin；
 *   3. 兜底 ws://localhost:8080（仅在没有 window 的极端环境）。
 *
 * 已经剥掉 `/api/v1` 后缀：WS 路由挂在根路径（后端 r.GET("/ws/dashboard")）。
 */

/** 去掉末尾斜杠与 /api/v1 后缀，返回形如 `ws://host:port` 的基址 */
export function normalizeWsBase(raw) {
  if (!raw) return ''
  let s = String(raw).trim().replace(/\/+$/, '')
  s = s.replace(/\/api\/v1$/i, '')
  return s
}

/**
 * @param {object} [opts]
 * @param {string} [opts.explicit] 显式覆盖（VITE_WS_BASE_URL）
 * @param {string} [opts.apiBase] API 基址（VITE_API_BASE_URL，可为相对路径）
 * @param {string} [opts.origin] 页面 origin（默认取 window.location.origin）
 * @param {string} [opts.fallback] 兜底基址
 * @returns {string} 形如 `ws://host:port` / `wss://host` 的基址，永不以 / 结尾
 */
export function deriveWsBase(opts = {}) {
  const explicit = normalizeWsBase(opts.explicit)
  if (explicit) return explicit

  const apiBase = String(opts.apiBase || '').trim()
  const origin = opts.origin !== undefined ? opts.origin : (typeof window !== 'undefined' ? window.location.origin : '')
  const fallback = opts.fallback === undefined ? 'ws://localhost:8080' : opts.fallback

  // 绝对 API 基址：协议换 ws/wss，host 照抄（端口一起照抄 —— 后端常和接口同端口）
  if (/^https?:\/\//i.test(apiBase)) {
    try {
      const u = new URL(apiBase)
      const scheme = u.protocol === 'https:' ? 'wss:' : 'ws:'
      return normalizeWsBase(`${scheme}//${u.host}`)
    } catch (e) {
      /* 解析不了就走下面的同源分支 */
    }
  }

  // 相对 API 基址（/api/v1）→ 同源：体验站与线上反代都是这条路
  if (origin && /^https?:\/\//i.test(origin)) {
    try {
      const u = new URL(origin)
      const scheme = u.protocol === 'https:' ? 'wss:' : 'ws:'
      return normalizeWsBase(`${scheme}//${u.host}`)
    } catch (e) {
      /* ignore */
    }
  }

  return normalizeWsBase(fallback)
}

/**
 * 页面里用的便捷版：吃 import.meta.env，返回 `${base}${path}`
 * @param {string} path 形如 `/ws/dashboard`
 * @param {object} [env] 便于测试注入
 */
export function buildWsUrl(path, env) {
  const e = env || (import.meta && import.meta.env) || {}
  const base = deriveWsBase({ explicit: e.VITE_WS_BASE_URL, apiBase: e.VITE_API_BASE_URL })
  const p = String(path || '').startsWith('/') ? path : `/${path || ''}`
  return `${base}${p}`
}
