// 跳转判别：把「这条链接该由谁来跳」从页面里剥出来。
//
// 起因（2026-12-27）：证书详情弹窗要加一个「验证来源批次」入口，链接由后端
// `verify_url` 给出——可能是站内路由（`/dpp-scan?batch=…`），也可能是签发方
// 给的绝对地址。页面里直接判断会让这段逻辑无法被单测覆盖（该页模板在 jsdom 里
// 编译不过），于是抽成纯函数：页面只负责「拿到 kind 就动手」。
//
// 三种 kind：
//   none     没有链接 → 不渲染入口（不给点了没反应的按钮）
//   internal 站内路径 → 交给 vue-router（保住 SPA，不整页刷新）
//   external 绝对地址 → 整页跳转（把外链塞给 router.push 会跳成站内 404）
//   其余（相对路径、伪协议 javascript: 等）一律 invalid：宁可不动，不猜。

const ABSOLUTE_URL = /^(?:[a-z][a-z0-9+.-]*:)?\/\//i

/**
 * @param {unknown} raw 后端给的 verify_url
 * @returns {{kind: 'none'|'internal'|'external'|'invalid', href: string}}
 */
export function resolveLinkTarget(raw) {
  const url = String(raw == null ? '' : raw).trim()
  if (!url) return { kind: 'none', href: '' }
  // `//host/path` 是协议相对地址，也属于站外
  if (ABSOLUTE_URL.test(url)) return { kind: 'external', href: url }
  if (url.startsWith('/')) return { kind: 'internal', href: url }
  return { kind: 'invalid', href: '' }
}
