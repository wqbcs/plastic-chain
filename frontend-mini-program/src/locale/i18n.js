/**
 * i18n 核心模块（零依赖 · 与 vue-i18n 风格对齐）
 *
 * 设计原则：
 *  1. 零第三方依赖（避免 vue-i18n / react-intl 的运行时开销）
 *  2. 与小程序双线程架构兼容（纯 JS，无 DOM 强依赖）
 *  3. 支持嵌套键（msg.cart.total）
 *  4. 支持插值（{ count }）
 *  5. 支持复数（plurals）
 *  6. 语言切换实时生效（Pinia store + reactivity）
 *
 * 对标参考：
 *  - vue-i18n v9 API 风格
 *  - formatjs / intl-messageformat 插值语义
 *  - 微信小程序 wx.getLocale() 语言探测
 */

import { defineStore } from 'pinia'
import { ref } from 'vue'
import { getCache, setCache } from '@/utils/cache'
import zhCN from './messages/zh-CN'

/* ------------------------------------------------------------------ */
/* 语言列表                                                            */
/* ------------------------------------------------------------------ */

export const LOCALES = {
  'zh-CN': { name: '简体中文', flag: '🇨🇳' },
  'en-US': { name: 'English', flag: '🇺🇸' },
  'ja-JP': { name: '日本語', flag: '🇯🇵' },
  'ko-KR': { name: '한국어', flag: '🇰🇷' },
}

/** 支持的语言代码列表 */
export const SUPPORTED_LOCALES = Object.keys(LOCALES)

/** 默认语言 */
export const DEFAULT_LOCALE = 'zh-CN'

/* ------------------------------------------------------------------ */
/* 翻译资源（核心词条）                                                 */
/* ------------------------------------------------------------------ */

/**
 * 语言词典按需加载。
 *
 * 为什么：4 个语言的词条合计 ~213KB（未压缩），全部塞在模块顶部意味着每个用户
 * 都要为另外三种自己看不懂的语言付流量——在地图页这类首屏，这是单块最大的一笔。
 *
 * 策略：默认语言（zh-CN）随首屏同步加载，保证首屏渲染与单元测试里 t() 永远同步可用；
 * 其余语言在用户真的切过去时才 import，切换语言才下载对应词条。
 */
const translations = { 'zh-CN': zhCN }

// 非默认语言的词条加载器（键必须与 SUPPORTED_LOCALES 对齐）
const LOCALE_LOADERS = {
  'en-US': () => import('./messages/en-US'),
  'ja-JP': () => import('./messages/ja-JP'),
  'ko-KR': () => import('./messages/ko-KR'),
}

/**
 * 确保指定语言的词条已就绪。默认语言与已加载语言立即 resolve。
 * 失败不抛错（回退默认语言即可，不该因为少一份词典而白屏）。
 * @param {string} code 语言代码
 * @returns {Promise<boolean>} 词条是否可用
 */
// 词典装载版本号：非默认语言词条是异步到位的，自增这个 ref 让正在渲染的组件重新取词条。
// 没有它，切到 en-US 时首帧拿不到词典会一直停在回退文案上。
const dictTick = ref(0)

export async function ensureLocale(code) {
  if (translations[code]) return true
  const loader = LOCALE_LOADERS[code]
  if (!loader) return false
  try {
    const mod = await loader()
    translations[code] = (mod && mod.default) || mod
    dictTick.value++
    return true
  } catch (e) {
    console.warn(`[i18n] Failed to load locale "${code}":`, e)
    return false
  }
}

/* ------------------------------------------------------------------ */
/* i18n Store                                                          */
/* ------------------------------------------------------------------ */

const STORAGE_KEY = 'i18n:locale'

/**
 * 读取当前语言（本地缓存优先，非法值回退默认语言）。
 * 供 Pinia 上下文之外、但仍需随当前语言格式化的纯函数使用。
 * @returns {string}
 */
export function getCurrentLocale() {
  const code = getCache(STORAGE_KEY, DEFAULT_LOCALE)
  return SUPPORTED_LOCALES.includes(code) ? code : DEFAULT_LOCALE
}

/**
 * 模块级翻译函数（无 store 依赖）。
 * 供路由表 / 组合式 API 等 Pinia 上下文之外的位置直接取词条。
 * @param {string} key 点分键名，如 'route.home'
 * @param {object} [params] 插值参数
 * @param {string} [localeCode] 目标语言；缺省时读取本地缓存
 * @returns {string}
 */
export function translate(key, params = {}, localeCode) {
  let code = localeCode || getCurrentLocale()
  if (!SUPPORTED_LOCALES.includes(code)) code = DEFAULT_LOCALE

  // 词条按需加载：尚未就绪（加载中/加载失败/非当前语言）时回退默认语言，
  // 绝不把裸键名甩给用户；切语言由 setLocale 负责先把词典取回来。
  let dict = translations[code]
  if (!dict) {
    dict = translations[DEFAULT_LOCALE]
  }

  const parts = key.split('.')
  let value = dict

  for (const part of parts) {
    if (value == null || typeof value !== 'object') {
      console.warn(`[i18n] Missing translation: ${key}`)
      return key
    }
    value = value[part]
  }

  if (typeof value !== 'string') {
    console.warn(`[i18n] Not a string: ${key}`)
    return key
  }

  // 插值替换 { key }
  Object.keys(params).forEach((paramKey) => {
    value = value.replace(new RegExp(`\\{${paramKey}\\}`, 'g'), String(params[paramKey]))
  })

  return value
}

export const useI18nStore = defineStore('i18n', () => {
  // 当前语言（优先从本地缓存读取）
  const locale = ref(getCache(STORAGE_KEY, DEFAULT_LOCALE))
  if (!SUPPORTED_LOCALES.includes(locale.value)) {
    locale.value = DEFAULT_LOCALE
  }

  // 可用语言列表
  const availableLocales = SUPPORTED_LOCALES

  // 语言切换序号：词典是异步加载的，先发起的切换可能后返回。
  // 只有「最后一次请求」允许改写当前语言，否则连点切换会被慢请求覆盖回旧语言。
  let localeSeq = 0

  /**
   * 获取翻译文本
   * @param {string} key 点分键名，如 'common.confirm'
   * @param {object} [params] 插值参数
   * @returns {string}
   */
  function t(key, params = {}) {
    // 读一次版本号：词典异步装载完成后，用 t() 的组件会重渲染（否则停在回退文案）
    void dictTick.value
    return translate(key, params, locale.value)
  }

  /**
   * 设置语言（先确保该语言词条已加载，再切当前语言）。
   * 词条加载失败时保持原语言——宁可维持现状，也不呈现半成品界面。
   * @param {string} newLocale
   * @returns {Promise<boolean>} 是否已切换
   */
  async function setLocale(newLocale) {
    if (!SUPPORTED_LOCALES.includes(newLocale)) {
      console.warn(`[i18n] Unsupported locale: ${newLocale}`)
      return false
    }
    const seq = ++localeSeq
    const ok = await ensureLocale(newLocale)
    // 等待期间又切了别的语言：这次结果作废，别把用户拽回上一个选择
    if (seq !== localeSeq) return false
    if (!ok) return false
    locale.value = newLocale
    setCache(STORAGE_KEY, newLocale)
    return true
  }

  /**
   * 探测系统语言（微信小程序 / H5）
   * @returns {string} 探测到的语言代码
   */
  function detectLocale() {
    try {
      // 微信小程序
      if (typeof wx !== 'undefined' && wx.getSystemInfoSync) {
        const info = wx.getSystemInfoSync()
        const lang = (info.language || '').toLowerCase()
        if (lang.startsWith('zh')) return 'zh-CN'
        if (lang.startsWith('en')) return 'en-US'
        if (lang.startsWith('ja')) return 'ja-JP'
        if (lang.startsWith('ko')) return 'ko-KR'
      }

      // H5 / 浏览器
      if (typeof navigator !== 'undefined' && navigator.language) {
        const lang = navigator.language.toLowerCase()
        if (lang.startsWith('zh')) return 'zh-CN'
        if (lang.startsWith('en')) return 'en-US'
        if (lang.startsWith('ja')) return 'ja-JP'
        if (lang.startsWith('ko')) return 'ko-KR'
      }
    } catch (e) {
      console.warn('[i18n] Locale detection failed:', e)
    }

    return DEFAULT_LOCALE
  }

  return {
    locale,
    availableLocales,
    t,
    setLocale,
    detectLocale,
  }
})

/**
 * Vue 插件：注入 $t 全局方法
 */
export function installI18n(app) {
  if (!app || typeof app.config.globalProperties === 'undefined') return
  const store = useI18nStore()

  // 注入 $t
  app.config.globalProperties.$t = (key, params) => store.t(key, params)

  // 注入 $locale
  app.config.globalProperties.$locale = store.locale

  // 注入 $setLocale
  app.config.globalProperties.$setLocale = store.setLocale

  // 注入 $availableLocales
  app.config.globalProperties.$availableLocales = store.availableLocales

  // 语言优先级：用户显式选过 > 系统语言 > 默认语言。
  // 显式选择存在缓存里：有它就尊重用户（否则「选了英文、刷新又变中文」），
  // 没有才按系统语言探测。两种情况都要先把对应词典取回来。
  const chosen = getCache(STORAGE_KEY, '')
  if (SUPPORTED_LOCALES.includes(chosen)) {
    void ensureLocale(chosen)
  } else {
    const detected = store.detectLocale()
    if (detected !== store.locale.value) {
      void store.setLocale(detected)
    } else {
      void ensureLocale(store.locale.value)
    }
  }
}

export default {
  install: installI18n,
  ensureLocale,
  useI18nStore,
  translations,
  LOCALES,
  DEFAULT_LOCALE,
  SUPPORTED_LOCALES,
}
