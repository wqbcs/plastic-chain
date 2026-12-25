/**
 * UX-6 无障碍核心模块（零依赖 · document 可选）
 *
 * 设计依据：docs/R15-a11y-ARCHITECTURE.md
 *
 * 为什么不直接用 focus-trap / @vue-a11y/announcer：
 *  - R14 §A1 已硬性否决「依赖 document 的第三方 a11y 库」——微信小程序双线程架构
 *    逻辑层无完整 DOM，那类库一行都跑不了。
 *  - 因此这里做一层**薄适配**：算法与 API 语义严格对齐业界标准
 *    （focus-trap / tabbable / @vue-a11y/announcer / vue-a11y-utils），
 *    但所有 DOM 访问走 hasDOM() 守卫，无 DOM 时降级为安全 no-op / buffer。
 *
 * 本模块不 import 任何 npm 包，也不 import vue（可被非组件代码调用）。
 */

/* ------------------------------------------------------------------ */
/* 运行时能力探测                                                        */
/* ------------------------------------------------------------------ */

/**
 * 当前运行时是否具备可操作的 DOM。
 * 浏览器 / jsdom → true；微信小程序逻辑层 / SSR / 纯 node → false。
 * @returns {boolean}
 */
export function hasDOM() {
  return (
    typeof document !== 'undefined' &&
    document !== null &&
    typeof document.createElement === 'function'
  )
}

/* ------------------------------------------------------------------ */
/* ID 生成（对齐 vue-a11y-utils 的 useId）                               */
/* ------------------------------------------------------------------ */

let __idSeed = 0

/**
 * 生成进程内稳定唯一的 ID，用于 aria-labelledby / aria-describedby 关联。
 * @param {string} [prefix='a11y'] 前缀
 * @returns {string}
 */
export function useId(prefix = 'a11y') {
  __idSeed += 1
  return `${prefix}-${__idSeed}`
}

/** 仅测试使用：重置 ID 计数器，保证用例可重复。 */
export function __resetIdSeed() {
  __idSeed = 0
}

/* ------------------------------------------------------------------ */
/* ARIA 属性生成（双端一次书写）                                          */
/* ------------------------------------------------------------------ */

// 驼峰 → aria-短横线。仅处理 ARIA 语义键，其余原样透传。
const ARIA_KEYS = new Set([
  'label',
  'labelledby',
  'describedby',
  'hidden',
  'live',
  'atomic',
  'busy',
  'current',
  'disabled',
  'expanded',
  'selected',
  'checked',
  'pressed',
  'controls',
  'haspopup',
  'modal',
  'valuenow',
  'valuemin',
  'valuemax',
  'valuetext',
  'setsize',
  'posinset',
  'level',
  'required',
  'invalid',
  'orientation',
  'relevant',
])

function normalizeAriaKey(key) {
  // labelledBy → labelledby；描述性驼峰统一压平（ARIA 属性名本身全小写）
  return String(key).replace(/([a-z0-9])([A-Z])/g, '$1$2').toLowerCase()
}

/**
 * 把语义对象转成 aria-* 属性对象（对齐 vue-a11y-utils 的 ariaToAttrs）。
 * 值为 undefined / null 的键被丢弃；布尔值转成 'true' / 'false' 字符串。
 *
 * @example ariaToAttrs({ label: '关闭', hidden: true }) // { 'aria-label': '关闭', 'aria-hidden': 'true' }
 * @param {Record<string, any>} obj
 * @returns {Record<string, string>}
 */
export function ariaToAttrs(obj) {
  const out = {}
  if (!obj || typeof obj !== 'object') return out
  Object.keys(obj).forEach((rawKey) => {
    const value = obj[rawKey]
    if (value === undefined || value === null || value === '') return
    const key = normalizeAriaKey(rawKey)
    if (!ARIA_KEYS.has(key)) return
    out[`aria-${key}`] = typeof value === 'boolean' ? String(value) : String(value)
  })
  return out
}

/**
 * 生成**双端**无障碍属性：W3C ARIA（role）+ 微信小程序（aria-role）。
 * 同一份模板在 H5 与小程序两端都能被读屏正确解析。
 *
 * @param {object} spec
 * @param {string} [spec.role] 角色，如 'button' / 'alert' / 'status'
 * @param {string} [spec.label] 无障碍名称
 * @param {boolean} [spec.hidden] 是否对辅助技术隐藏（装饰性元素置 true）
 * @param {string} [spec.live] 'polite' | 'assertive' | 'off'
 * @param {...any} spec.rest 其余 ARIA 语义键，见 ARIA_KEYS
 * @returns {Record<string, string>}
 */
export function ariaProps(spec = {}) {
  const { role, ...rest } = spec || {}
  const attrs = ariaToAttrs(rest)
  if (role) {
    attrs.role = String(role)
    // 微信小程序原生无障碍属性（aria-component，基础库 ≥2.7.1）
    attrs['aria-role'] = String(role)
  }
  return attrs
}

/* ------------------------------------------------------------------ */
/* WCAG 对比度（1.4.3 / 1.4.6 / 1.4.11）                                */
/* ------------------------------------------------------------------ */

function parseHex(color) {
  if (typeof color !== 'string') return null
  let hex = color.trim().replace(/^#/, '')
  if (hex.length === 3) hex = hex.split('').map((c) => c + c).join('')
  if (!/^[0-9a-fA-F]{6}$/.test(hex)) return null
  return [
    parseInt(hex.slice(0, 2), 16),
    parseInt(hex.slice(2, 4), 16),
    parseInt(hex.slice(4, 6), 16),
  ]
}

function channelLuminance(c) {
  const s = c / 255
  return s <= 0.04045 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4
}

/**
 * WCAG 2.1 相对亮度。
 * @param {string} color '#rgb' / '#rrggbb'
 * @returns {number} 0..1，非法输入返回 NaN
 */
export function relativeLuminance(color) {
  const rgb = parseHex(color)
  if (!rgb) return NaN
  const [r, g, b] = rgb.map(channelLuminance)
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

/**
 * WCAG 2.1 对比度。黑白为 21:1，同色为 1:1。
 * @param {string} fg 前景色
 * @param {string} bg 背景色
 * @returns {number} 对比度（≥1），非法输入返回 NaN
 */
export function contrastRatio(fg, bg) {
  const l1 = relativeLuminance(fg)
  const l2 = relativeLuminance(bg)
  if (Number.isNaN(l1) || Number.isNaN(l2)) return NaN
  const hi = Math.max(l1, l2)
  const lo = Math.min(l1, l2)
  return (hi + 0.05) / (lo + 0.05)
}

/** WCAG 各场景阈值。 */
export const CONTRAST_THRESHOLDS = {
  AA: 4.5, // 1.4.3 正文
  AA_LARGE: 3, // 1.4.3 大字号（≥18.66px 粗体 / ≥24px）
  AAA: 7, // 1.4.6 增强
  AAA_LARGE: 4.5,
  NON_TEXT: 3, // 1.4.11 图形与 UI 组件边界
}

/**
 * 判定一组前景/背景是否达标。
 * @param {string} fg
 * @param {string} bg
 * @param {keyof typeof CONTRAST_THRESHOLDS} [level='AA']
 * @returns {boolean}
 */
export function meetsContrast(fg, bg, level = 'AA') {
  const threshold = CONTRAST_THRESHOLDS[level]
  if (!threshold) return false
  const ratio = contrastRatio(fg, bg)
  if (Number.isNaN(ratio)) return false
  // 浮点容差：4.4999999 视为达标
  return ratio + 1e-6 >= threshold
}

/**
 * 项目主题令牌（与 App.vue 的 CSS 变量保持单一真源）。
 * 单测会逐项断言其对比度，防止有人把颜色改浅导致回归。
 */
export const THEME_TOKENS = {
  primary: '#1F4D33', // 深森林绿，承载白字（白字 9.69:1）
  primaryDeep: '#173A26', // 主卡渐变暗部
  primaryTint: '#E7EFE8', // 浅绿底/标签底
  accent: '#E0A33C', // 琥珀金，仅用于图标/亮点/大色块，不作正文
  brandGreen: '#4CAF50', // 装饰性品牌绿，仅用于大色块/图形（非文本）
  textPrimary: '#1E2A22', // 石墨黑绿
  textSecondary: '#5C6B61', // 灰绿（白底 5.63:1 / 米白底 4.99:1）
  textTertiary: '#9AA69D', // 浅灰，占位/禁用，不作正文
  line: '#E6E2D8',
  danger: '#C62828', // 由 #f44336 提升（3.68:1 → 5.62:1）
  surface: '#FFFFFF',
  background: '#F4F1EA', // 暖米白
}

/* ------------------------------------------------------------------ */
/* Tabbable 元素发现（精简自 tabbable）                                   */
/* ------------------------------------------------------------------ */

const FOCUSABLE_SELECTOR = [
  'a[href]',
  'area[href]',
  'button',
  'input',
  'select',
  'textarea',
  'details > summary',
  'iframe',
  'object',
  'embed',
  'audio[controls]',
  'video[controls]',
  '[contenteditable]:not([contenteditable="false"])',
  '[tabindex]',
].join(',')

function isDisabled(el) {
  if (el.disabled) return true
  if (el.getAttribute && el.getAttribute('aria-disabled') === 'true') return true
  // fieldset[disabled] 内的控件（summary/legend 例外简化处理）
  let node = el.parentElement
  while (node) {
    if (node.tagName === 'FIELDSET' && node.disabled) return true
    node = node.parentElement
  }
  return false
}

function isHiddenFromAT(el) {
  let node = el
  while (node && node.nodeType === 1) {
    if (node.hasAttribute && (node.hasAttribute('hidden') || node.hasAttribute('inert'))) return true
    if (node.getAttribute && node.getAttribute('aria-hidden') === 'true') return true
    node = node.parentElement
  }
  return false
}

function isRendered(el) {
  // jsdom 下 offsetWidth 恒为 0，因此不能用尺寸判定；只在真实浏览器里生效。
  if (typeof el.getClientRects !== 'function') return true
  const style = typeof getComputedStyle === 'function' ? getComputedStyle(el) : null
  if (style && (style.display === 'none' || style.visibility === 'hidden')) return false
  return true
}

/**
 * 按**文档顺序**收集匹配 selector 的后代元素。
 *
 * 为什么不直接用 querySelectorAll：规范要求返回文档序，但 jsdom 对
 * **选择器列表**（逗号分隔）的实现是按选择器分组返回的
 * （实测 `a[href],button` 会把所有 a 排在所有 button 前面）。
 * 焦点顺序对无障碍是硬要求，不能依赖这个实现差异，因此改为前序 DFS 自行遍历。
 */
function collectInDomOrder(container, selector) {
  const out = []
  const walk = (node) => {
    for (let child = node.firstElementChild; child; child = child.nextElementSibling) {
      if (typeof child.matches === 'function' && child.matches(selector)) out.push(child)
      walk(child)
    }
  }
  walk(container)
  return out
}

/**
 * 获取容器内**可 Tab 到**的元素，按 tab 顺序排序。
 * 排序规则遵循浏览器规范：正 tabindex 优先（升序，同值按 DOM 序），
 * 其后是 tabindex=0 / 隐式可聚焦元素（DOM 序）。
 *
 * @param {Element|null} container
 * @returns {HTMLElement[]}
 */
export function getTabbables(container) {
  if (!hasDOM() || !container || typeof container.querySelectorAll !== 'function') return []
  const candidates = collectInDomOrder(container, FOCUSABLE_SELECTOR)
  const result = []
  candidates.forEach((el, domIndex) => {
    const attr = el.getAttribute('tabindex')
    const tabIndex = attr === null ? (el.tabIndex || 0) : parseInt(attr, 10)
    if (Number.isNaN(tabIndex) || tabIndex < 0) return
    if (isDisabled(el)) return
    if (isHiddenFromAT(el)) return
    if (!isRendered(el)) return
    result.push({ el, tabIndex, domIndex })
  })
  result.sort((a, b) => {
    if (a.tabIndex === b.tabIndex) return a.domIndex - b.domIndex
    if (a.tabIndex === 0) return 1
    if (b.tabIndex === 0) return -1
    return a.tabIndex - b.tabIndex
  })
  return result.map((item) => item.el)
}

/* ------------------------------------------------------------------ */
/* Announcer（对齐 @vue-a11y/announcer）                                */
/* ------------------------------------------------------------------ */

const SR_ONLY_STYLE =
  'position:absolute;width:1px;height:1px;margin:-1px;padding:0;' +
  'overflow:hidden;clip:rect(0 0 0 0);clip-path:inset(50%);white-space:nowrap;border:0;'

/**
 * 屏幕阅读器播报器。
 *
 * 关键实现细节（来自 NVDA/VoiceOver 实测共识）：
 *  - 必须**先清空再写入**，否则连续播报相同文本时读屏不会触发。
 *  - polite 用于常规状态，assertive 仅用于错误/阻断（会打断当前播报）。
 *  - 无 DOM 时进入 buffer 模式：消息入队 + 触发订阅者回调，
 *    小程序侧可据此接 wx.showToast 或自定义播报组件。
 */
export class Announcer {
  constructor(options = {}) {
    this.delay = typeof options.delay === 'number' ? options.delay : 50
    this.buffer = []
    this.subscribers = new Set()
    this.regions = null
    this.timers = []
    if (hasDOM()) this._mountRegions()
  }

  _mountRegions() {
    const make = (politeness) => {
      const el = document.createElement('div')
      el.setAttribute('aria-live', politeness)
      el.setAttribute('aria-atomic', 'true')
      el.setAttribute('role', politeness === 'assertive' ? 'alert' : 'status')
      el.setAttribute('data-a11y-announcer', politeness)
      el.setAttribute('style', SR_ONLY_STYLE)
      document.body.appendChild(el)
      return el
    }
    this.regions = { polite: make('polite'), assertive: make('assertive') }
  }

  /**
   * 播报一条消息。
   * @param {string} message 文本内容
   * @param {object} [options]
   * @param {boolean} [options.assertive=false] 是否使用 assertive 通道
   * @param {'polite'|'assertive'} [options.politeness] 显式指定通道（优先于 assertive）
   * @returns {boolean} 是否成功进入播报流程
   */
  announce(message, options = {}) {
    const text = typeof message === 'string' ? message.trim() : ''
    if (!text) return false
    const politeness =
      options.politeness || (options.assertive ? 'assertive' : 'polite')

    this.buffer.push({ message: text, politeness, at: Date.now() })
    if (this.buffer.length > 50) this.buffer.shift()
    this.subscribers.forEach((fn) => {
      try {
        fn(text, politeness)
      } catch {
        /* 订阅者异常绝不影响主流程 */
      }
    })

    if (!this.regions) return true // buffer 模式（无 DOM）

    const region = this.regions[politeness] || this.regions.polite
    // 先清空，触发 mutation，读屏才会重复播报同一文本
    region.textContent = ''
    const timer = setTimeout(() => {
      region.textContent = text
    }, this.delay)
    this.timers.push(timer)
    return true
  }

  /** 便捷方法：polite 通道。 */
  polite(message) {
    return this.announce(message, { politeness: 'polite' })
  }

  /** 便捷方法：assertive 通道（错误/阻断）。 */
  assertive(message) {
    return this.announce(message, { politeness: 'assertive' })
  }

  /**
   * 订阅播报事件（小程序侧接 wx.showToast 的挂载点）。
   * @param {(message: string, politeness: string) => void} fn
   * @returns {() => void} 取消订阅
   */
  subscribe(fn) {
    if (typeof fn !== 'function') return () => {}
    this.subscribers.add(fn)
    return () => this.subscribers.delete(fn)
  }

  /** 读取最近一条播报（供测试与调试）。 */
  last() {
    return this.buffer.length ? this.buffer[this.buffer.length - 1] : null
  }

  /** 清理定时器与 DOM 区域。 */
  destroy() {
    this.timers.forEach(clearTimeout)
    this.timers = []
    this.subscribers.clear()
    this.buffer = []
    if (this.regions) {
      Object.values(this.regions).forEach((el) => {
        if (el && el.parentNode) el.parentNode.removeChild(el)
      })
      this.regions = null
    }
  }
}

let __announcer = null

/**
 * 获取全局 Announcer 单例（懒创建）。
 * @returns {Announcer}
 */
export function getAnnouncer() {
  if (!__announcer) __announcer = new Announcer()
  return __announcer
}

/** 销毁全局单例（测试隔离用）。 */
export function resetAnnouncer() {
  if (__announcer) __announcer.destroy()
  __announcer = null
}

/**
 * 快捷播报（模块级函数，非组件代码也能调用）。
 * @param {string} message
 * @param {object} [options]
 */
export function announce(message, options) {
  return getAnnouncer().announce(message, options)
}

/* ------------------------------------------------------------------ */
/* FocusTrap（精简自 focus-trap，遵循 WAI-ARIA APG dialog 模式）           */
/* ------------------------------------------------------------------ */

/** 全局 trap 栈：后进先出，支持弹层套弹层。 */
const trapStack = []

function resolveNode(target, container) {
  if (!target) return null
  if (typeof target === 'string') {
    if (!hasDOM()) return null
    return (container || document).querySelector(target)
  }
  if (typeof target === 'function') return resolveNode(target(), container)
  if (target.nodeType === 1) return target
  if (target.value && target.value.nodeType === 1) return target.value // Vue ref
  return null
}

function safeFocus(el, preventScroll) {
  if (!el || typeof el.focus !== 'function') return false
  try {
    el.focus({ preventScroll: preventScroll !== false })
  } catch {
    try {
      el.focus()
    } catch {
      return false
    }
  }
  return true
}

/**
 * 创建焦点陷阱。行为契约对齐 focus-trap：
 *  - activate：记录当前焦点 → 聚焦 initialFocus / 首个 tabbable / fallbackFocus
 *  - Tab 到末尾环绕到首个；Shift+Tab 到首个环绕到末尾
 *  - focusin 逃逸自动拉回
 *  - Escape 停用（escapeDeactivates 默认 true）
 *  - deactivate：出栈、恢复上层 trap、把焦点还给触发元素
 *
 * 明确不实现（避免半成品幻觉）：Shadow DOM 穿透、跨容器正 tabindex 排序、
 * clickOutsideDeactivates 指针拦截、isolateSubtrees。需要时请引 focus-trap 真身。
 *
 * @param {Element|string|{value: Element}} target 容器
 * @param {object} [options]
 * @returns {{activate: Function, deactivate: Function, pause: Function, unpause: Function, active: boolean, paused: boolean}}
 */
export function createFocusTrap(target, options = {}) {
  const config = {
    escapeDeactivates: true,
    returnFocus: true,
    preventScroll: true,
    ...options,
  }

  const trap = {
    active: false,
    paused: false,
    activate,
    deactivate,
    pause,
    unpause,
    // 测试可见的内部状态
    get container() {
      return resolveNode(target)
    },
  }

  let returnFocusNode = null

  function tabbables() {
    return getTabbables(resolveNode(target))
  }

  function focusInitial() {
    const container = resolveNode(target)
    if (!container) return
    const initial = resolveNode(config.initialFocus, container)
    if (initial && safeFocus(initial, config.preventScroll)) return
    const list = tabbables()
    if (list.length) {
      safeFocus(list[0], config.preventScroll)
      return
    }
    const fallback = resolveNode(config.fallbackFocus, container) || container
    if (fallback && fallback.nodeType === 1) {
      if (!fallback.hasAttribute('tabindex')) fallback.setAttribute('tabindex', '-1')
      safeFocus(fallback, config.preventScroll)
    }
  }

  function onKeyDown(event) {
    if (!trap.active || trap.paused) return
    if (event.key === 'Escape' || event.key === 'Esc') {
      if (config.escapeDeactivates) {
        event.preventDefault()
        deactivate()
      }
      return
    }
    if (event.key !== 'Tab') return

    const list = tabbables()
    if (!list.length) {
      event.preventDefault()
      return
    }
    const first = list[0]
    const last = list[list.length - 1]
    const current = document.activeElement
    const container = resolveNode(target)
    const inside = container && container.contains(current)

    if (event.shiftKey) {
      if (!inside || current === first || current === container) {
        event.preventDefault()
        safeFocus(last, config.preventScroll)
      }
    } else if (!inside || current === last) {
      event.preventDefault()
      safeFocus(first, config.preventScroll)
    }
  }

  function onFocusIn(event) {
    if (!trap.active || trap.paused) return
    const container = resolveNode(target)
    if (!container) return
    if (container.contains(event.target)) return
    // 焦点逃逸 → 拉回
    event.stopImmediatePropagation?.()
    focusInitial()
  }

  function bind() {
    if (!hasDOM()) return
    document.addEventListener('keydown', onKeyDown, true)
    document.addEventListener('focusin', onFocusIn, true)
  }

  function unbind() {
    if (!hasDOM()) return
    document.removeEventListener('keydown', onKeyDown, true)
    document.removeEventListener('focusin', onFocusIn, true)
  }

  function activate() {
    if (trap.active) return trap
    if (!hasDOM()) {
      trap.active = true // 无 DOM 环境记录状态但不做任何 DOM 操作
      return trap
    }
    returnFocusNode =
      resolveNode(config.setReturnFocus) ||
      (document.activeElement && document.activeElement !== document.body
        ? document.activeElement
        : null)

    // 暂停上一层 trap（嵌套弹层）
    const top = trapStack[trapStack.length - 1]
    if (top && top !== trap) top.pause()
    trapStack.push(trap)

    trap.active = true
    trap.paused = false
    bind()
    focusInitial()
    if (typeof config.onActivate === 'function') config.onActivate()
    return trap
  }

  function deactivate(opts = {}) {
    if (!trap.active) return trap
    trap.active = false
    trap.paused = false
    unbind()

    const index = trapStack.indexOf(trap)
    if (index >= 0) trapStack.splice(index, 1)
    const top = trapStack[trapStack.length - 1]
    if (top) top.unpause()

    const shouldReturn = opts.returnFocus !== undefined ? opts.returnFocus : config.returnFocus
    if (shouldReturn && returnFocusNode) safeFocus(returnFocusNode, config.preventScroll)
    returnFocusNode = null

    if (typeof config.onDeactivate === 'function') config.onDeactivate()
    return trap
  }

  function pause() {
    if (!trap.active || trap.paused) return trap
    trap.paused = true
    unbind()
    return trap
  }

  function unpause() {
    if (!trap.active || !trap.paused) return trap
    trap.paused = false
    bind()
    return trap
  }

  return trap
}

/** 仅测试使用：清空 trap 栈。 */
export function __resetTrapStack() {
  while (trapStack.length) {
    const t = trapStack.pop()
    if (t && t.active) {
      t.active = false
    }
  }
}

/* ------------------------------------------------------------------ */
/* Vue 指令                                                            */
/* ------------------------------------------------------------------ */

function applyAria(el, value) {
  if (!el || !el.setAttribute) return
  const spec = typeof value === 'string' ? { label: value } : value || {}
  const attrs = ariaProps(spec)
  Object.keys(attrs).forEach((key) => el.setAttribute(key, attrs[key]))
}

/**
 * v-a11y-label：为图标按钮 / 纯图形元素补无障碍名称（双端属性）。
 * 用法：
 *   <van-icon v-a11y-label="'关闭'" />
 *   <div v-a11y-label="{ role: 'button', label: '重试', hidden: false }" />
 */
export const a11yLabelDirective = {
  mounted(el, binding) {
    applyAria(el, binding.value)
  },
  updated(el, binding) {
    if (binding.value !== binding.oldValue) applyAria(el, binding.value)
  },
}

/**
 * v-a11y-trap-focus：值为真时激活焦点陷阱，为假时释放。
 * 用法：<div v-a11y-trap-focus="visible">…弹层内容…</div>
 *       <div v-a11y-trap-focus="{ active: visible, initialFocus: '#name' }">
 */
export const a11yTrapFocusDirective = {
  mounted(el, binding) {
    const raw = binding.value
    const opts = raw && typeof raw === 'object' && !Array.isArray(raw) ? raw : {}
    const active = raw && typeof raw === 'object' ? !!raw.active : !!raw
    el.__a11yTrap = createFocusTrap(el, opts)
    if (active) el.__a11yTrap.activate()
  },
  updated(el, binding) {
    if (!el.__a11yTrap) return
    const raw = binding.value
    const active = raw && typeof raw === 'object' ? !!raw.active : !!raw
    if (active && !el.__a11yTrap.active) el.__a11yTrap.activate()
    else if (!active && el.__a11yTrap.active) el.__a11yTrap.deactivate()
  },
  unmounted(el) {
    if (el.__a11yTrap) {
      el.__a11yTrap.deactivate()
      el.__a11yTrap = null
    }
  },
}

/**
 * v-a11y-focus-return：元素卸载时把焦点还给挂载前的活动元素。
 * 适用于「不需要完整陷阱、但需要焦点归位」的轻量弹层 / 抽屉。
 */
export const a11yFocusReturnDirective = {
  mounted(el) {
    if (!hasDOM()) return
    el.__a11yReturnNode =
      document.activeElement && document.activeElement !== document.body
        ? document.activeElement
        : null
  },
  unmounted(el) {
    if (el.__a11yReturnNode) {
      safeFocus(el.__a11yReturnNode, true)
      el.__a11yReturnNode = null
    }
  },
}

/**
 * v-a11y-skip-link：「跳至主内容」链接。键盘用户按下的第一个 Tab 应命中它。
 * 平时视觉隐藏，获得焦点时显形（不用 display:none，否则读屏也读不到）。
 * 用法：<a v-a11y-skip-link="'#main'">跳至主内容</a>
 */
export const a11ySkipLinkDirective = {
  mounted(el, binding) {
    if (!el.setAttribute) return
    const targetSel = typeof binding.value === 'string' ? binding.value : '#main'
    el.setAttribute('href', targetSel)
    el.setAttribute('data-a11y-skip-link', targetSel)
    el.classList?.add('a11y-skip-link')
    el.__a11ySkipHandler = (event) => {
      if (!hasDOM()) return
      const dest = document.querySelector(targetSel)
      if (!dest) return
      event.preventDefault()
      if (!dest.hasAttribute('tabindex')) dest.setAttribute('tabindex', '-1')
      safeFocus(dest, false)
      announce('已跳至主内容')
    }
    el.addEventListener('click', el.__a11ySkipHandler)
  },
  unmounted(el) {
    if (el.__a11ySkipHandler) {
      el.removeEventListener('click', el.__a11ySkipHandler)
      el.__a11ySkipHandler = null
    }
  },
}

/**
 * v-a11y-autofocus：挂载后聚焦（带 preventScroll，避免打断入场动画）。
 * 比原生 autofocus 可靠：Vue 动态挂载时原生 autofocus 常常不触发。
 */
export const a11yAutofocusDirective = {
  mounted(el, binding) {
    if (binding.value === false) return
    // 下一帧再聚焦，等待过渡/挂载完成
    setTimeout(() => safeFocus(el, true), 0)
  },
}

/** 全部指令的注册表（名称对齐 vue-a11y-directives）。 */
export const a11yDirectives = {
  'a11y-label': a11yLabelDirective,
  'a11y-trap-focus': a11yTrapFocusDirective,
  'a11y-focus-return': a11yFocusReturnDirective,
  'a11y-skip-link': a11ySkipLinkDirective,
  'a11y-autofocus': a11yAutofocusDirective,
}

/**
 * Vue 插件：一次性注册所有 a11y 指令并预热 Announcer。
 * 用法：app.use(installA11y)
 * @param {import('vue').App} app
 */
export function installA11y(app) {
  if (!app || typeof app.directive !== 'function') return
  Object.keys(a11yDirectives).forEach((name) => {
    app.directive(name, a11yDirectives[name])
  })
  // 提前挂载 aria-live 区域，避免首次播报因区域尚未插入而丢失
  getAnnouncer()
  app.config.globalProperties.$announce = announce
}

export default {
  install: installA11y,
}
