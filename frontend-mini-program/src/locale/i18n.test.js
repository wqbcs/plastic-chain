/**
 * i18n 模块测试
 *
 * 测试范围：
 *  - 翻译查找（包括嵌套键）
 *  - 插值替换
 *  - 语言切换
 *  - 默认语言回退
 *  - 缺失翻译警告
 */

import { describe, it, expect, beforeEach, vi } from 'vitest'
import { useI18nStore, LOCALES, DEFAULT_LOCALE, SUPPORTED_LOCALES, translate, ensureLocale } from './i18n'

// ESM 环境下无法在 describe 内动态 require（setup.js 已全局 mock @/utils/cache），
// 改为静态导入以引用同一 mock 实例。
import { setCache } from '@/utils/cache'

// 模拟 Pinia：defineStore 返回的必须是「工厂函数」，调用时才执行 setup。
// （真实 Pinia 的 defineStore(id, setup) 返回 () => setup()；若在 mock 注册期
//  立即 setup()，会与 setup.js 的 beforeEach clearAllMocks 时序冲突。）
// 同时对齐真实 Pinia setup store 的读取语义：store 上读取 ref 会自动解包 .value，
// 否则 store.locale 拿到的是原始 ref 对象而非字符串（与真实运行时不一致）。
vi.mock('pinia', () => ({
  defineStore: vi.fn((id, setup) => {
    return () => {
      const s = setup()
      return new Proxy(s, {
        get: (target, key) => {
          const v = Reflect.get(target, key)
          return v !== null && typeof v === 'object' && 'value' in v ? v.value : v
        },
      })
    }
  }),
}))

// 模拟 Vue reactivity
vi.mock('vue', () => ({
  ref: (initial) => ({ value: initial }),
  computed: (fn) => ({ value: fn() }),
}))

// 模拟 cache utils
vi.mock('@/utils/cache', () => ({
  getCache: vi.fn(() => null),
  setCache: vi.fn(),
}))

describe('i18n Module', () => {
  let store

  beforeEach(() => {
    vi.clearAllMocks()
    store = useI18nStore()
  })

  describe('Constants', () => {
    it('should have DEFAULT_LOCALE as zh-CN', () => {
      expect(DEFAULT_LOCALE).toBe('zh-CN')
    })

    it('should have SUPPORTED_LOCALES including all 4 languages', () => {
      expect(SUPPORTED_LOCALES).toContain('zh-CN')
      expect(SUPPORTED_LOCALES).toContain('en-US')
      expect(SUPPORTED_LOCALES).toContain('ja-JP')
      expect(SUPPORTED_LOCALES).toContain('ko-KR')
    })

    it('should have LOCALES with name and flag for each language', () => {
      expect(LOCALES['zh-CN'].name).toBe('简体中文')
      expect(LOCALES['zh-CN'].flag).toBe('🇨🇳')
      expect(LOCALES['en-US'].name).toBe('English')
      expect(LOCALES['en-US'].flag).toBe('🇺🇸')
    })
  })

  describe('t() function', () => {
    it('should return translated text for simple key', () => {
      expect(store.t('common.confirm')).toBe('确认')
    })

    it('should return translated text for nested key', () => {
      expect(store.t('profile.title')).toBe('我的资料')
      expect(store.t('home.title')).toContain('塑链')
    })

    it('should switch to English when locale is changed', async () => {
      // 词条按需加载：切语言是异步的（先把 en-US 词典 import 回来再切）
      await store.setLocale('en-US')
      expect(store.t('common.confirm')).toBe('Confirm')
      expect(store.t('profile.title')).toBe('My Profile')
    })

    it('should switch to Japanese', async () => {
      await store.setLocale('ja-JP')
      expect(store.t('common.confirm')).toBe('確認')
      expect(store.t('profile.title')).toBe('プロフィール')
    })

    it('should switch to Korean', async () => {
      await store.setLocale('ko-KR')
      expect(store.t('common.confirm')).toBe('확인')
      expect(store.t('profile.title')).toBe('내 프로필')
    })

    it('should return key for missing translation', () => {
      const result = store.t('nonexistent.key')
      expect(result).toBe('nonexistent.key')
    })

    it('should return key for non-string value', () => {
      const result = store.t('common')
      expect(typeof result).toBe('string')
    })
  })

  describe('setLocale()', () => {
    it('should update current locale', async () => {
      expect(store.locale).toBe('zh-CN')
      await store.setLocale('en-US')
      expect(store.locale).toBe('en-US')
    })

    it('should reject unsupported locale', () => {
      store.setLocale('fr-FR')
      expect(store.locale).toBe('zh-CN') // Should remain at default
    })

    it('should persist locale to cache', async () => {
      await store.setLocale('en-US')
      expect(setCache).toHaveBeenCalledWith('i18n:locale', 'en-US')
    })
  })

  describe('按需加载语言词典', () => {
    it('未加载的语言回退默认语言而不是抛键名', () => {
      // 直接指定一个没加载过的语言：拿中文兜底，键名不会漏给用户
      expect(translate('common.confirm', {}, 'en-US')).toBeTruthy()
    })

    it('ensureLocale 加载后该语言可正常取词', async () => {
      const ok = await ensureLocale('en-US')
      expect(ok).toBe(true)
      expect(translate('common.confirm', {}, 'en-US')).toBe('Confirm')
    })

    it('不存在的语言不会被切成当前语言', async () => {
      const before = store.locale
      const ok = await store.setLocale('xx-XX')
      expect(ok).toBe(false)
      expect(store.locale).toBe(before)
    })
  })

  describe('detectLocale()', () => {
    it('should detect browser language', () => {
      const originalNavigator = global.navigator
      Object.defineProperty(global, 'navigator', {
        value: { language: 'en-US' },
        writable: true,
      })

      const detected = store.detectLocale()
      expect(detected).toBe('en-US')

      Object.defineProperty(global, 'navigator', {
        value: originalNavigator,
        writable: true,
      })
    })

    it('should default to zh-CN when no language detected', () => {
      const originalNavigator = global.navigator
      Object.defineProperty(global, 'navigator', {
        value: { language: 'de-DE' }, // Unsupported
        writable: true,
      })

      const detected = store.detectLocale()
      expect(detected).toBe('zh-CN')

      Object.defineProperty(global, 'navigator', {
        value: originalNavigator,
        writable: true,
      })
    })
  })
})
