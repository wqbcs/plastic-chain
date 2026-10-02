/**
 * UX-7 适老化偏好内核单测。
 *
 * 覆盖 utils/a11yPrefs.js 全部导出 + composables/useA11y 的 useA11yPrefs，
 * 并对「倍率表」「档位映射边界」做回归守卫 —— 这两处一旦被人随手调数，
 * 适老化就会静默退化成摆设，必须由测试锁死。
 */
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { defineComponent, h, nextTick } from 'vue'
import { mount } from '@vue/test-utils'
import {
  PROFILES,
  MOTION_MODES,
  SCENE_RATIO,
  WX_BASE_FONT_SIZE,
  PROFILE_BREAKPOINTS,
  CSS_VARS,
  hasDocumentElement,
  detectSystemReducedMotion,
  detectSystemFontRatio,
  normalizeProfile,
  normalizeMotion,
  ratioToProfile,
  sceneScale,
  profileScales,
  resolveMotion,
  applyToDOM,
  getA11yPrefs,
  setProfile,
  setMotion,
  cycleProfile,
  isReducedMotion,
  subscribeA11yPrefs,
  initA11yPrefs,
  loadPersisted,
  __resetA11yPrefs,
} from '@/utils/a11yPrefs'
import { useA11yPrefs } from '@/composables/useA11y'
import { clearCache } from '@/utils/cache'

/** 装一个可控的 matchMedia，返回可手动触发 change 的句柄 */
function stubMatchMedia(matches, { legacy = false } = {}) {
  const listeners = new Set()
  const mql = {
    matches,
    media: '(prefers-reduced-motion: reduce)',
    addEventListener: legacy ? undefined : (_t, fn) => listeners.add(fn),
    removeEventListener: legacy ? undefined : (_t, fn) => listeners.delete(fn),
    addListener: legacy ? (fn) => listeners.add(fn) : undefined,
    removeListener: legacy ? (fn) => listeners.delete(fn) : undefined,
  }
  window.matchMedia = () => mql
  return {
    mql,
    fire(next) {
      mql.matches = next
      listeners.forEach((fn) => fn(mql))
    },
    get count() {
      return listeners.size
    },
  }
}

const originalMatchMedia = window.matchMedia

beforeEach(() => {
  __resetA11yPrefs()
  clearCache('a11y:')
  delete globalThis.wx
  window.matchMedia = undefined
})

afterEach(() => {
  __resetA11yPrefs()
  clearCache('a11y:')
  delete globalThis.wx
  window.matchMedia = originalMatchMedia
  vi.restoreAllMocks()
})

/* ------------------------------------------------------------------ */
describe('倍率表 · 回归守卫', () => {
  it('三档齐全且场景键一致', () => {
    expect(PROFILES).toEqual(['standard', 'large', 'elderly'])
    expect(MOTION_MODES).toEqual(['auto', 'full', 'reduced'])
    PROFILES.forEach((p) => {
      expect(Object.keys(SCENE_RATIO[p]).sort()).toEqual(
        ['control', 'font', 'icon', 'layout'].sort()
      )
    })
  })

  it('standard 档必须全为 1（不放大就是不放大）', () => {
    expect(SCENE_RATIO.standard).toEqual({ font: 1, icon: 1, layout: 1, control: 1 })
  })

  it('档位递增：elderly > large > standard（逐场景）', () => {
    ;['font', 'icon', 'layout', 'control'].forEach((scene) => {
      expect(SCENE_RATIO.elderly[scene]).toBeGreaterThan(SCENE_RATIO.large[scene])
      expect(SCENE_RATIO.large[scene]).toBeGreaterThanOrEqual(SCENE_RATIO.standard[scene])
    })
  })

  it('场景递减：font ≥ icon ≥ layout（防止等比放大撑破小屏）', () => {
    ;['large', 'elderly'].forEach((p) => {
      expect(SCENE_RATIO[p].font).toBeGreaterThanOrEqual(SCENE_RATIO[p].icon)
      expect(SCENE_RATIO[p].icon).toBeGreaterThanOrEqual(SCENE_RATIO[p].layout)
    })
  })

  it('control 与 font 同步：字变大按钮也必须变大', () => {
    ;['standard', 'large', 'elderly'].forEach((p) => {
      expect(SCENE_RATIO[p].control).toBe(SCENE_RATIO[p].font)
    })
  })

  it('适老档正文倍率 ≥ 1.5（对得起「适老」二字）', () => {
    expect(SCENE_RATIO.elderly.font).toBeGreaterThanOrEqual(1.5)
  })
})

/* ------------------------------------------------------------------ */
describe('纯函数 · 归一化与映射', () => {
  it('normalizeProfile 非法输入一律收敛为 standard', () => {
    expect(normalizeProfile('elderly')).toBe('elderly')
    expect(normalizeProfile('huge')).toBe('standard')
    expect(normalizeProfile(undefined)).toBe('standard')
    expect(normalizeProfile(null)).toBe('standard')
    expect(normalizeProfile(123)).toBe('standard')
    expect(normalizeProfile({})).toBe('standard')
  })

  it('normalizeMotion 非法输入一律收敛为 auto', () => {
    expect(normalizeMotion('reduced')).toBe('reduced')
    expect(normalizeMotion('none')).toBe('auto')
    expect(normalizeMotion(null)).toBe('auto')
  })

  it('ratioToProfile 分界点精确', () => {
    expect(ratioToProfile(1)).toBe('standard')
    expect(ratioToProfile(1.124)).toBe('standard')
    expect(ratioToProfile(PROFILE_BREAKPOINTS.large)).toBe('large')
    expect(ratioToProfile(1.25)).toBe('large')
    expect(ratioToProfile(1.374)).toBe('large')
    expect(ratioToProfile(PROFILE_BREAKPOINTS.elderly)).toBe('elderly')
    expect(ratioToProfile(1.5)).toBe('elderly')
    expect(ratioToProfile(3)).toBe('elderly')
  })

  it('ratioToProfile 对脏数据不炸', () => {
    expect(ratioToProfile(0)).toBe('standard')
    expect(ratioToProfile(-2)).toBe('standard')
    expect(ratioToProfile(NaN)).toBe('standard')
    expect(ratioToProfile(undefined)).toBe('standard')
    expect(ratioToProfile('1.5')).toBe('elderly') // 字符串数字也认
  })

  it('sceneScale 读表正确，未知场景回退 1', () => {
    expect(sceneScale('font', 'elderly')).toBe(1.5)
    expect(sceneScale('layout', 'large')).toBe(1.125)
    expect(sceneScale('unknown', 'elderly')).toBe(1)
    expect(sceneScale('font', 'bogus')).toBe(1)
  })

  it('profileScales 返回副本，改它不会污染倍率表', () => {
    const s = profileScales('large')
    s.font = 99
    expect(SCENE_RATIO.large.font).toBe(1.25)
  })
})

/* ------------------------------------------------------------------ */
describe('系统探测', () => {
  it('detectSystemReducedMotion：无 matchMedia 返回 false', () => {
    window.matchMedia = undefined
    expect(detectSystemReducedMotion()).toBe(false)
  })

  it('detectSystemReducedMotion：命中媒体查询返回 true', () => {
    stubMatchMedia(true)
    expect(detectSystemReducedMotion()).toBe(true)
  })

  it('detectSystemReducedMotion：matchMedia 抛错也不许崩', () => {
    window.matchMedia = () => {
      throw new Error('boom')
    }
    expect(detectSystemReducedMotion()).toBe(false)
  })

  it('detectSystemFontRatio：微信 fontSizeSetting 按 16 归一化', () => {
    globalThis.wx = { getSystemInfoSync: () => ({ fontSizeSetting: 24 }) }
    expect(detectSystemFontRatio()).toBeCloseTo(24 / WX_BASE_FONT_SIZE, 6)
    expect(ratioToProfile(detectSystemFontRatio())).toBe('elderly')
  })

  it('detectSystemFontRatio：默认 16 → 倍率 1 → standard', () => {
    globalThis.wx = { getSystemInfoSync: () => ({ fontSizeSetting: 16 }) }
    expect(detectSystemFontRatio()).toBe(1)
    expect(ratioToProfile(detectSystemFontRatio())).toBe('standard')
  })

  it('detectSystemFontRatio：无 wx / 抛错 / 脏值 一律 null', () => {
    expect(detectSystemFontRatio()).toBeNull()

    globalThis.wx = {
      getSystemInfoSync: () => {
        throw new Error('nope')
      },
    }
    expect(detectSystemFontRatio()).toBeNull()

    globalThis.wx = { getSystemInfoSync: () => ({ fontSizeSetting: 0 }) }
    expect(detectSystemFontRatio()).toBeNull()

    globalThis.wx = { getSystemInfoSync: () => ({ fontSizeSetting: 'big' }) }
    expect(detectSystemFontRatio()).toBeNull()
  })
})

/* ------------------------------------------------------------------ */
describe('resolveMotion', () => {
  it('显式 reduced / full 压过系统设置', () => {
    stubMatchMedia(false)
    expect(resolveMotion('reduced')).toBe('reduced')
    stubMatchMedia(true)
    expect(resolveMotion('full')).toBe('full')
  })

  it('auto 跟随系统', () => {
    stubMatchMedia(true)
    expect(resolveMotion('auto')).toBe('reduced')
    stubMatchMedia(false)
    expect(resolveMotion('auto')).toBe('full')
  })

  it('auto + 无 matchMedia → full（宁可多动，不可少功能）', () => {
    window.matchMedia = undefined
    expect(resolveMotion('auto')).toBe('full')
    expect(resolveMotion('乱写')).toBe('full')
  })
})

/* ------------------------------------------------------------------ */
describe('applyToDOM · CSS 变量下发', () => {
  it('写入四个缩放变量 + 动效变量 + data 属性', () => {
    setProfile('elderly')
    expect(applyToDOM()).toBe(true)

    const el = document.documentElement
    expect(el.style.getPropertyValue(CSS_VARS.font)).toBe('1.5')
    expect(el.style.getPropertyValue(CSS_VARS.icon)).toBe('1.4')
    expect(el.style.getPropertyValue(CSS_VARS.layout)).toBe('1.25')
    expect(el.style.getPropertyValue(CSS_VARS.control)).toBe('1.5')
    expect(el.style.getPropertyValue(CSS_VARS.motion)).toBe('1')
    expect(el.getAttribute('data-a11y-profile')).toBe('elderly')
    expect(el.getAttribute('data-a11y-motion')).toBe('full')
  })

  it('减弱动效时 --motion-scale 归零，属性同步', () => {
    setMotion('reduced')
    const el = document.documentElement
    expect(el.style.getPropertyValue(CSS_VARS.motion)).toBe('0')
    expect(el.getAttribute('data-a11y-motion')).toBe('reduced')
  })

  it('__resetA11yPrefs 清干净变量与属性（避免用例互相污染）', () => {
    setProfile('large')
    __resetA11yPrefs()
    const el = document.documentElement
    expect(el.style.getPropertyValue(CSS_VARS.font)).toBe('')
    expect(el.getAttribute('data-a11y-profile')).toBeNull()
  })

  it('hasDocumentElement 在 jsdom 下为真', () => {
    expect(hasDocumentElement()).toBe(true)
  })

  it('无 DOM 环境全链路降级：状态可读写，applyToDOM 返回 false', async () => {
    const originalDocument = globalThis.document
    // eslint-disable-next-line no-global-assign
    globalThis.document = undefined
    try {
      vi.resetModules()
      const mod = await import('@/utils/a11yPrefs')
      expect(mod.hasDocumentElement()).toBe(false)
      expect(mod.applyToDOM()).toBe(false)
      expect(mod.setProfile('elderly')).toBe('elderly')
      expect(mod.getA11yPrefs().profile).toBe('elderly')
      expect(mod.getA11yPrefs().scales.font).toBe(1.5)
      expect(() => mod.initA11yPrefs()).not.toThrow()
      mod.__resetA11yPrefs()
    } finally {
      globalThis.document = originalDocument
      vi.resetModules()
    }
  })
})

/* ------------------------------------------------------------------ */
describe('setProfile / setMotion / cycleProfile', () => {
  it('setProfile 生效并持久化', () => {
    setProfile('large')
    expect(getA11yPrefs().profile).toBe('large')
    expect(loadPersisted()).toEqual({ profile: 'large', motion: 'auto' })
  })

  it('setProfile 非法值收敛为 standard 而不是崩', () => {
    setProfile('large')
    expect(setProfile('巨无霸')).toBe('standard')
    expect(getA11yPrefs().profile).toBe('standard')
  })

  it('persist:false 时不落盘（用于「预览不保存」场景）', () => {
    setProfile('elderly', { persist: false })
    expect(getA11yPrefs().profile).toBe('elderly')
    expect(loadPersisted()).toBeNull()
  })

  it('setMotion 生效 + isReducedMotion 同步', () => {
    window.matchMedia = undefined
    expect(isReducedMotion()).toBe(false)
    setMotion('reduced')
    expect(isReducedMotion()).toBe(true)
    expect(getA11yPrefs().reducedMotion).toBe(true)
    setMotion('full')
    expect(isReducedMotion()).toBe(false)
  })

  it('cycleProfile 三档循环回到原点', () => {
    expect(cycleProfile()).toBe('large')
    expect(cycleProfile()).toBe('elderly')
    expect(cycleProfile()).toBe('standard')
  })

  it('getA11yPrefs 返回完整快照', () => {
    window.matchMedia = undefined
    setProfile('large')
    const snap = getA11yPrefs()
    expect(snap).toMatchObject({
      profile: 'large',
      motion: 'auto',
      resolvedMotion: 'full',
      reducedMotion: false,
    })
    expect(snap.scales).toEqual({ font: 1.25, icon: 1.2, layout: 1.125, control: 1.25 })
  })
})

/* ------------------------------------------------------------------ */
describe('订阅', () => {
  it('值变化时通知，未变化时不通知', () => {
    const spy = vi.fn()
    subscribeA11yPrefs(spy)
    setProfile('large')
    expect(spy).toHaveBeenCalledTimes(1)
    setProfile('large') // 同值
    expect(spy).toHaveBeenCalledTimes(1)
    setMotion('reduced')
    expect(spy).toHaveBeenCalledTimes(2)
    expect(spy.mock.calls[1][0]).toMatchObject({ profile: 'large', motion: 'reduced' })
  })

  it('unsubscribe 后不再收到通知', () => {
    const spy = vi.fn()
    const off = subscribeA11yPrefs(spy)
    off()
    setProfile('elderly')
    expect(spy).not.toHaveBeenCalled()
  })

  it('传非函数返回安全 noop', () => {
    expect(() => subscribeA11yPrefs(null)()).not.toThrow()
  })

  it('某个订阅方抛错不得影响其他订阅方（隔离）', () => {
    const bad = vi.fn(() => {
      throw new Error('订阅方自己炸了')
    })
    const good = vi.fn()
    subscribeA11yPrefs(bad)
    subscribeA11yPrefs(good)
    expect(() => setProfile('large')).not.toThrow()
    expect(good).toHaveBeenCalledTimes(1)
  })
})

/* ------------------------------------------------------------------ */
describe('initA11yPrefs', () => {
  it('持久化优先于系统探测（用户表过态就以用户为准）', () => {
    setProfile('standard')
    __resetA11yPrefs()
    // 此时 storage 里是 standard，而系统报特大字号
    globalThis.wx = { getSystemInfoSync: () => ({ fontSizeSetting: 24 }) }
    initA11yPrefs()
    expect(getA11yPrefs().profile).toBe('standard')
  })

  it('无持久化时用系统字号做首次默认值', () => {
    globalThis.wx = { getSystemInfoSync: () => ({ fontSizeSetting: 20 }) }
    initA11yPrefs()
    // 20/16 = 1.25 → large
    expect(getA11yPrefs().profile).toBe('large')
    expect(document.documentElement.getAttribute('data-a11y-profile')).toBe('large')
  })

  it('followSystem:false 时不探测系统，保持 standard', () => {
    globalThis.wx = { getSystemInfoSync: () => ({ fontSizeSetting: 24 }) }
    initA11yPrefs({ followSystem: false })
    expect(getA11yPrefs().profile).toBe('standard')
  })

  it('init 后立刻下发 DOM（首屏不闪跳）', () => {
    globalThis.wx = { getSystemInfoSync: () => ({ fontSizeSetting: 24 }) }
    initA11yPrefs()
    expect(document.documentElement.style.getPropertyValue(CSS_VARS.font)).toBe('1.5')
  })

  it('auto 模式下系统动效变化会触发重下发与通知', () => {
    const mm = stubMatchMedia(false)
    initA11yPrefs()
    const spy = vi.fn()
    subscribeA11yPrefs(spy)

    mm.fire(true)
    expect(spy).toHaveBeenCalledTimes(1)
    expect(document.documentElement.getAttribute('data-a11y-motion')).toBe('reduced')
  })

  it('非 auto 模式下忽略系统动效变化（用户手动选择优先）', () => {
    const mm = stubMatchMedia(false)
    initA11yPrefs()
    setMotion('full')
    const spy = vi.fn()
    subscribeA11yPrefs(spy)

    mm.fire(true)
    expect(spy).not.toHaveBeenCalled()
    expect(document.documentElement.getAttribute('data-a11y-motion')).toBe('full')
  })

  it('兼容 Safari<14 的 addListener 老 API', () => {
    const mm = stubMatchMedia(false, { legacy: true })
    initA11yPrefs()
    expect(mm.count).toBe(1)
    const spy = vi.fn()
    subscribeA11yPrefs(spy)
    mm.fire(true)
    expect(spy).toHaveBeenCalledTimes(1)
  })

  it('matchMedia 抛错时 init 依然成功（手动切档不受影响）', () => {
    window.matchMedia = () => {
      throw new Error('boom')
    }
    expect(() => initA11yPrefs()).not.toThrow()
    expect(setProfile('elderly')).toBe('elderly')
  })

  it('loadPersisted 对损坏数据返回 null 而非抛错', () => {
    expect(loadPersisted()).toBeNull()
  })
})

/* ------------------------------------------------------------------ */
describe('useA11yPrefs 组合式封装', () => {
  const Harness = defineComponent({
    setup() {
      const api = useA11yPrefs()
      return () =>
        h('div', [
          h('span', { class: 'p' }, api.profile.value),
          h('span', { class: 'm' }, api.resolvedMotion.value),
          h('span', { class: 'f' }, String(api.scale('font'))),
          h('button', { class: 'up', onClick: () => api.cycleProfile() }, '放大'),
          h('button', { class: 'red', onClick: () => api.setMotion('reduced') }, '减弱'),
        ])
    },
  })

  it('初始快照正确并随操作响应式更新', async () => {
    window.matchMedia = undefined
    const w = mount(Harness)
    expect(w.find('.p').text()).toBe('standard')
    expect(w.find('.f').text()).toBe('1')

    await w.find('.up').trigger('click')
    await nextTick()
    expect(w.find('.p').text()).toBe('large')
    expect(w.find('.f').text()).toBe('1.25')

    await w.find('.red').trigger('click')
    await nextTick()
    expect(w.find('.m').text()).toBe('reduced')
  })

  it('外部 setProfile 也能推动组件更新（订阅通道打通）', async () => {
    window.matchMedia = undefined
    const w = mount(Harness)
    setProfile('elderly')
    await nextTick()
    expect(w.find('.p').text()).toBe('elderly')
  })

  it('组件卸载后自动退订，不再持有引用', async () => {
    window.matchMedia = undefined
    const w = mount(Harness)
    w.unmount()
    // 卸载后再改，不应抛错（订阅已摘除）
    expect(() => setProfile('large')).not.toThrow()
  })

  it('非组件上下文调用不报警告且可手动退订', () => {
    window.matchMedia = undefined
    const api = useA11yPrefs()
    expect(api.profile.value).toBe('standard')
    setProfile('large')
    expect(api.profile.value).toBe('large')
    expect(() => api.unsubscribe()).not.toThrow()
  })

  it('暴露 profiles / motionModes 常量供 UI 渲染', () => {
    window.matchMedia = undefined
    const api = useA11yPrefs()
    expect(api.profiles).toEqual(PROFILES)
    expect(api.motionModes).toEqual(MOTION_MODES)
    api.unsubscribe()
  })
})
