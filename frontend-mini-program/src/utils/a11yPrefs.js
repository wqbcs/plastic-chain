/**
 * UX-7 适老化偏好内核：字号档位 + 动效强度。
 *
 * 设计对标（详见 docs/R15-ux7-scaling-motion-ARCHITECTURE.md）：
 *   - 京东 NutUI-React `src/utils/scale-f.ts`
 *     借鉴「档位（profile）× 场景（scene）二维倍率」+ CSS 变量下发 + canUseDom 守卫。
 *     档位名 standard / large / elderly 与其保持一致，便于将来平替。
 *     差异：NutUI 的 1.15 / 1.3 偏保守，本项目按 WCAG 1.4.4（文本可放大 200% 不丢内容）
 *     与国标适老化诉求提到 1.25 / 1.5，并对 layout / icon 场景做**递减**倍率，
 *     避免整页等比放大直接撑破小屏布局。
 *   - LingYanSi/blog#153《h5 适老化终极方案》
 *     借鉴「必须留反缩放逃生舱」与「安卓侧拿不到系统字体倍率」的现实结论；
 *     其 `html.font-zoom-N` class 方案本项目改用 `data-a11y-profile` 属性选择器（更干净）。
 *   - Gitee/uni-fontSync
 *     借鉴归一化洞察：各端返回值语义不同（安卓给倍率、iOS 给绝对磅值），
 *     必须先归一化成「倍率」再映射档位。微信 `fontSizeSetting` 给的是绝对 px，基准 16。
 *
 * 硬约束：
 *   1. 零第三方依赖；
 *   2. 无 DOM 环境（微信小程序逻辑层 / SSR / 单测 no-DOM 分支）全部安全降级，
 *      状态仍可读写与订阅，只是不下发 CSS 变量；
 *   3. 任何存储/系统 API 异常都不得阻断渲染，一律 try/catch 吞掉走默认值。
 */
import { getCache, setCache } from '@/utils/cache'

/* ------------------------------------------------------------------ */
/* 常量                                                                 */
/* ------------------------------------------------------------------ */

/** 字号档位。与 NutUI-React ScaleProfile 同名。 */
export const PROFILES = ['standard', 'large', 'elderly']

/** 动效模式：auto=跟随系统，full=完整，reduced=减弱。 */
export const MOTION_MODES = ['auto', 'full', 'reduced']

/** 缩放场景。NutUI 为 layout|font|icon|lego，本项目把 lego 换成更贴合的 control。 */
export const SCENES = ['font', 'icon', 'layout', 'control']

/**
 * 档位 × 场景倍率表。
 *
 * 用显式表而非公式：可读、可测、可被评审逐格 review。
 * - font：正文，吃满倍率（WCAG 1.4.4 的主战场）
 * - control：按钮/输入的最小触控高度，跟随 font，保证字大了点击区也大
 * - icon：略缓，图标过大既丑又挤
 * - layout：最缓，间距/圆角等比放大会直接撑破 375px 小屏
 */
export const SCENE_RATIO = {
  standard: { font: 1, icon: 1, layout: 1, control: 1 },
  large: { font: 1.25, icon: 1.2, layout: 1.125, control: 1.25 },
  elderly: { font: 1.5, icon: 1.4, layout: 1.25, control: 1.5 },
}

/** 微信 `fontSizeSetting` 的默认值（绝对 px），用作归一化基准。 */
export const WX_BASE_FONT_SIZE = 16

/** 归一化倍率 → 档位的分界点。 */
export const PROFILE_BREAKPOINTS = { large: 1.125, elderly: 1.375 }

/** 持久化键（走 utils/cache 的命名空间）。 */
export const STORAGE_KEY = 'a11y:prefs'

/** 下发到 :root 的 CSS 变量名。 */
export const CSS_VARS = {
  font: '--fs-scale',
  icon: '--icon-scale',
  layout: '--layout-scale',
  control: '--control-scale',
  motion: '--motion-scale',
}

/* ------------------------------------------------------------------ */
/* 环境探测                                                             */
/* ------------------------------------------------------------------ */

/** 是否存在可操作的 document.documentElement。 */
export function hasDocumentElement() {
  return (
    typeof document !== 'undefined' &&
    document !== null &&
    !!document.documentElement &&
    typeof document.documentElement.setAttribute === 'function'
  )
}

/**
 * 读取系统「减弱动效」偏好。
 * 无 DOM / 无 matchMedia / 抛错 一律返回 false（宁可多动，不可少功能）。
 * @returns {boolean}
 */
export function detectSystemReducedMotion() {
  if (typeof window === 'undefined' || !window || typeof window.matchMedia !== 'function') {
    return false
  }
  try {
    return !!window.matchMedia('(prefers-reduced-motion: reduce)').matches
  } catch {
    return false
  }
}

/**
 * 读取系统字号倍率。
 *
 * 微信：`wx.getSystemInfoSync().fontSizeSetting` 返回**绝对 px**（默认 16），
 * 需除以基准归一化成倍率 —— 这是 uni-fontSync 踩过的坑。
 * H5：安卓浏览器/微信拿不到可靠值（见 LingYanSi 文），故直接返回 null，
 * 交给用户手动选档，不做不靠谱的猜测。
 *
 * @returns {number|null} 归一化倍率；不可用时 null
 */
export function detectSystemFontRatio() {
  try {
    if (typeof wx !== 'undefined' && wx && typeof wx.getSystemInfoSync === 'function') {
      const info = wx.getSystemInfoSync()
      const px = info && Number(info.fontSizeSetting)
      if (Number.isFinite(px) && px > 0) return px / WX_BASE_FONT_SIZE
    }
  } catch {
    /* 读不到就当没有，绝不阻断 */
  }
  return null
}

/* ------------------------------------------------------------------ */
/* 纯函数：归一化与映射                                                  */
/* ------------------------------------------------------------------ */

/** 收敛任意输入到合法档位，非法一律 standard。 */
export function normalizeProfile(profile) {
  return PROFILES.includes(profile) ? profile : 'standard'
}

/** 收敛任意输入到合法动效模式，非法一律 auto。 */
export function normalizeMotion(motion) {
  return MOTION_MODES.includes(motion) ? motion : 'auto'
}

/**
 * 归一化字号倍率 → 档位。
 * 分界点取相邻档位的中点偏下，保证 1.25 稳落 large、1.5 稳落 elderly。
 * @param {number} ratio
 * @returns {'standard'|'large'|'elderly'}
 */
export function ratioToProfile(ratio) {
  const r = Number(ratio)
  if (!Number.isFinite(r) || r <= 0) return 'standard'
  if (r >= PROFILE_BREAKPOINTS.elderly) return 'elderly'
  if (r >= PROFILE_BREAKPOINTS.large) return 'large'
  return 'standard'
}

/**
 * 取某档位下某场景的缩放倍率。
 * @param {'font'|'icon'|'layout'|'control'} scene
 * @param {'standard'|'large'|'elderly'} [profile]
 * @returns {number}
 */
export function sceneScale(scene, profile) {
  const row = SCENE_RATIO[normalizeProfile(profile)]
  const v = row[scene]
  return typeof v === 'number' ? v : 1
}

/** 档位 → 全场景倍率对象。 */
export function profileScales(profile) {
  const p = normalizeProfile(profile)
  return { ...SCENE_RATIO[p] }
}

/**
 * 把 motion 模式解析成最终生效值（auto 需要查系统）。
 * @param {'auto'|'full'|'reduced'} motion
 * @returns {'full'|'reduced'}
 */
export function resolveMotion(motion) {
  const m = normalizeMotion(motion)
  if (m === 'reduced') return 'reduced'
  if (m === 'full') return 'full'
  return detectSystemReducedMotion() ? 'reduced' : 'full'
}

/* ------------------------------------------------------------------ */
/* 状态与持久化                                                         */
/* ------------------------------------------------------------------ */

const state = {
  profile: 'standard',
  motion: 'auto',
  /** 是否已 init（避免重复挂 matchMedia 监听） */
  initialized: false,
}

const subscribers = new Set()
/** matchMedia 监听器的解绑函数 */
let unbindMediaListener = null

function notify() {
  const snap = getA11yPrefs()
  subscribers.forEach((fn) => {
    try {
      fn(snap)
    } catch {
      /* 订阅方自己的异常不许污染下发链路 */
    }
  })
}

/** 读持久化偏好；损坏/缺失一律返回 null。 */
export function loadPersisted() {
  try {
    const raw = getCache(STORAGE_KEY, null)
    if (!raw || typeof raw !== 'object') return null
    return {
      profile: normalizeProfile(raw.profile),
      motion: normalizeMotion(raw.motion),
    }
  } catch {
    return null
  }
}

function persist() {
  try {
    setCache(STORAGE_KEY, { profile: state.profile, motion: state.motion }, { ttl: 0 })
  } catch {
    /* 存储写失败不影响本次会话生效 */
  }
}

/* ------------------------------------------------------------------ */
/* DOM 下发                                                             */
/* ------------------------------------------------------------------ */

/**
 * 把当前状态下发到 :root（CSS 变量 + data 属性）。
 * 无 DOM 时静默跳过，返回 false。
 * @returns {boolean} 是否真的写入了 DOM
 */
export function applyToDOM() {
  if (!hasDocumentElement()) return false
  const el = document.documentElement
  const scales = profileScales(state.profile)
  const motion = resolveMotion(state.motion)

  try {
    el.style.setProperty(CSS_VARS.font, String(scales.font))
    el.style.setProperty(CSS_VARS.icon, String(scales.icon))
    el.style.setProperty(CSS_VARS.layout, String(scales.layout))
    el.style.setProperty(CSS_VARS.control, String(scales.control))
    // 动效开关做成数值变量，便于 CSS 里 calc(300ms * var(--motion-scale))
    el.style.setProperty(CSS_VARS.motion, motion === 'reduced' ? '0' : '1')
    // 属性选择器出口：[data-a11y-profile='elderly'] / [data-a11y-motion='reduced']
    el.setAttribute('data-a11y-profile', state.profile)
    el.setAttribute('data-a11y-motion', motion)
  } catch {
    return false
  }
  return true
}

/* ------------------------------------------------------------------ */
/* 对外 API                                                             */
/* ------------------------------------------------------------------ */

/**
 * 当前偏好快照。
 * @returns {{profile:string, motion:string, resolvedMotion:'full'|'reduced', scales:object, reducedMotion:boolean}}
 */
export function getA11yPrefs() {
  const resolvedMotion = resolveMotion(state.motion)
  return {
    profile: state.profile,
    motion: state.motion,
    resolvedMotion,
    reducedMotion: resolvedMotion === 'reduced',
    scales: profileScales(state.profile),
  }
}

/**
 * 设置字号档位。
 * @param {'standard'|'large'|'elderly'} profile
 * @param {{persist?: boolean}} [options]
 * @returns {string} 实际生效的档位
 */
export function setProfile(profile, options = {}) {
  const next = normalizeProfile(profile)
  const changed = next !== state.profile
  state.profile = next
  applyToDOM()
  if (options.persist !== false) persist()
  if (changed) notify()
  return next
}

/**
 * 设置动效模式。
 * @param {'auto'|'full'|'reduced'} motion
 * @param {{persist?: boolean}} [options]
 * @returns {string} 实际生效的模式
 */
export function setMotion(motion, options = {}) {
  const next = normalizeMotion(motion)
  const changed = next !== state.motion
  state.motion = next
  applyToDOM()
  if (options.persist !== false) persist()
  if (changed) notify()
  return next
}

/** 三档循环切换，用于「一键放大」按钮。 */
export function cycleProfile() {
  const idx = PROFILES.indexOf(state.profile)
  return setProfile(PROFILES[(idx + 1) % PROFILES.length])
}

/** 当前是否处于减弱动效（组件里最常用的判断）。 */
export function isReducedMotion() {
  return resolveMotion(state.motion) === 'reduced'
}

/**
 * 订阅偏好变化。
 * @param {(prefs: object) => void} fn
 * @returns {() => void} 取消订阅
 */
export function subscribeA11yPrefs(fn) {
  if (typeof fn !== 'function') return () => {}
  subscribers.add(fn)
  return () => subscribers.delete(fn)
}

/**
 * 初始化：持久化优先 → 系统探测兜底 → 下发 DOM → 监听系统动效变化。
 *
 * 优先级刻意如此：用户手动选过档位就以用户为准，
 * 系统字号只在「用户没表过态」时作为首次默认值（否则会出现
 * 用户明明选了标准、系统大字号又把他强行拉回大字的拉扯感）。
 *
 * @param {{followSystem?: boolean}} [options]
 * @returns {object} 初始化后的快照
 */
export function initA11yPrefs(options = {}) {
  const followSystem = options.followSystem !== false

  const persisted = loadPersisted()
  if (persisted) {
    state.profile = persisted.profile
    state.motion = persisted.motion
  } else if (followSystem) {
    const ratio = detectSystemFontRatio()
    if (ratio !== null) state.profile = ratioToProfile(ratio)
    state.motion = 'auto'
  }

  applyToDOM()

  // 系统动效偏好会被用户在运行时改（如 iOS 控制中心），auto 模式下要跟随。
  if (!state.initialized && typeof window !== 'undefined' && window && typeof window.matchMedia === 'function') {
    try {
      const mql = window.matchMedia('(prefers-reduced-motion: reduce)')
      const onChange = () => {
        if (state.motion !== 'auto') return
        applyToDOM()
        notify()
      }
      if (typeof mql.addEventListener === 'function') {
        mql.addEventListener('change', onChange)
        unbindMediaListener = () => mql.removeEventListener('change', onChange)
      } else if (typeof mql.addListener === 'function') {
        // Safari < 14 老 API
        mql.addListener(onChange)
        unbindMediaListener = () => mql.removeListener(onChange)
      }
    } catch {
      /* 监听挂不上就算了，手动切换依然可用 */
    }
  }

  state.initialized = true
  notify()
  return getA11yPrefs()
}

/** 测试专用：把模块恢复到出厂状态。 */
export function __resetA11yPrefs() {
  state.profile = 'standard'
  state.motion = 'auto'
  state.initialized = false
  subscribers.clear()
  if (typeof unbindMediaListener === 'function') {
    try {
      unbindMediaListener()
    } catch {
      /* ignore */
    }
  }
  unbindMediaListener = null
  if (hasDocumentElement()) {
    const el = document.documentElement
    Object.values(CSS_VARS).forEach((v) => el.style.removeProperty(v))
    el.removeAttribute('data-a11y-profile')
    el.removeAttribute('data-a11y-motion')
  }
}

export default {
  PROFILES,
  MOTION_MODES,
  SCENES,
  SCENE_RATIO,
  getA11yPrefs,
  setProfile,
  setMotion,
  cycleProfile,
  isReducedMotion,
  subscribeA11yPrefs,
  initA11yPrefs,
  sceneScale,
  ratioToProfile,
  resolveMotion,
}
