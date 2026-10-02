import DOMPurify from 'dompurify'

/**
 * XSS 防御工具 (OWASP A03:2021)。
 *
 * 背景：Vue 的文本插值 {{ }} 会自动转义，因此绝大多数场景下无需处理。
 * 但一旦使用 v-html 渲染富文本、或绑定 :href/:src 到用户可控 URL，就会绕过
 * 框架的转义，成为 XSS 注入点。本项目当前源码零 v-html / 零 innerHTML 直接写入，
 * 但为「未来任何富文本/用户内容渲染」提供默认安全的出口，避免有人随手写
 * v-html="userInput" 而引入漏洞。
 *
 * 设计原则（来自 5 份开源/官方调研）：
 *  - 采用业界标准 DOMPurify，不重复造轮子；
 *  - 默认禁止 script/object/embed/iframe 等危险标签与 on* 事件处理器；
 *  - URL 仅允许 http(s)/mailto/tel/锚点/相对路径，阻断 javascript: 协议；
 *  - 多层防御：前端净化 + 后端（nginx/Go 中间件）CSP 双保险。
 */

// 与后端 cspPolicy() 的「最小权限」理念一致：只允许渲染真正需要的标签/属性。
// 采用 DOMPurify 默认配置（已是最成熟的 XSS 净化器，对 SVG/MathML 亦有内建安全规则），
// 仅在此之上做显式加固。注意：不启用 USE_PROFILES，否则 FORBID_TAGS 的覆盖/放宽能力会失效。
const HTML_CONFIG = {
  // 高危标签一律禁止（即使 DOMPurify 默认也会剥离，这里显式声明意图）。
  FORBID_TAGS: [
    'script',
    'object',
    'embed',
    'iframe',
    'form',
    'input',
    'button',
    'link',
    'meta',
    'style',
  ],
  // 禁止所有 on* 事件处理器与表单动作劫持（javascript: 伪协议由 DOMPurify URI 净化与 sanitizeUrl 共同拦截）。
  FORBID_ATTR: [
    'onerror',
    'onload',
    'onclick',
    'onmouseover',
    'onmouseout',
    'onfocus',
    'onblur',
    'onkeyup',
    'onkeydown',
    'onchange',
    'oninput',
    'onsubmit',
    'formaction',
    'xlink:href',
  ],
}

/**
 * 净化 HTML 字符串，移除脚本与事件处理器，保留安全排版标签。
 * 非字符串输入一律返回空串，避免 DOMPurify 对 null/undefined 的不可预期行为。
 * @param {string} dirty 待净化的原始 HTML
 * @param {object} [options] 覆盖/追加的 DOMPurify 配置
 * @returns {string} 净化后的安全 HTML
 */
export function sanitizeHtml(dirty, options = {}) {
  if (typeof dirty !== 'string') return ''
  // DOMPurify.sanitize 在 jsdom/vitest 与浏览器中均可用。
  return DOMPurify.sanitize(dirty, { ...HTML_CONFIG, ...options })
}

// 仅允许的白名单协议。相对路径（/、#、//）与常见安全协议放行。
const SAFE_URL_RE = /^(https?:\/\/|mailto:|tel:|#|\/|\/\/)/i

/**
 * 净化 URL，阻断 javascript: 等可执行协议，避免 :href / :src 注入。
 * 注意：URL 净化属于前端体验增强；真正的权威净化必须在后端落库前完成。
 * @param {string} url 用户/接口提供的 URL
 * @returns {string} 安全 URL，或空串（不安全时）
 */
export function sanitizeUrl(url) {
  if (typeof url !== 'string') return ''
  const trimmed = url.trim()
  if (SAFE_URL_RE.test(trimmed)) return trimmed
  return ''
}

/**
 * v-safe-html 指令：等价于「永远经过净化的 v-html」。
 * 用法：<div v-safe-html="richText"></div>
 * 永远不要用原生 v-html 渲染可能含用户内容的字段。
 */
export const safeHtmlDirective = {
  mounted(el, binding) {
    el.innerHTML = sanitizeHtml(binding.value)
  },
  updated(el, binding) {
    el.innerHTML = sanitizeHtml(binding.value)
  },
}

/**
 * v-safe-link 指令：安全的 :href 绑定，自动剥离 javascript: 等危险协议。
 * 用法：<a v-safe-link="userUrl">查看</a>
 */
export const safeLinkDirective = {
  mounted(el, binding) {
    const safe = sanitizeUrl(binding.value)
    if (safe) el.setAttribute('href', safe)
    else el.removeAttribute('href')
  },
  updated(el, binding) {
    const safe = sanitizeUrl(binding.value)
    if (safe) el.setAttribute('href', safe)
    else el.removeAttribute('href')
  },
}
