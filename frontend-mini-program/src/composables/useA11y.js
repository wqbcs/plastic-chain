/**
 * UX-6 无障碍组合式 API。
 *
 * API 语义对齐 @vue-a11y/announcer 与 vue-a11y-utils，
 * 便于将来在纯 H5 场景无痛替换为上游库；但实现零依赖，
 * 且在无 DOM 运行时（微信小程序逻辑层）全部降级为安全 no-op。
 *
 * 详见 docs/R15-a11y-ARCHITECTURE.md
 */
import { onMounted, onBeforeUnmount, watch, unref, ref, computed, getCurrentInstance } from 'vue'
import { translate } from '@/locale/i18n'
import {
  getAnnouncer,
  announce as rawAnnounce,
  createFocusTrap,
  useId as rawUseId,
  hasDOM,
} from '@/utils/a11y'
import {
  detectSystemReducedMotion,
  getA11yPrefs,
  setProfile as rawSetProfile,
  setMotion as rawSetMotion,
  cycleProfile as rawCycleProfile,
  subscribeA11yPrefs,
  sceneScale,
  PROFILES,
  MOTION_MODES,
} from '@/utils/a11yPrefs'

/**
 * 播报能力（对齐 @vue-a11y/announcer 的 useAnnouncer）。
 * @returns {{announce: Function, polite: Function, assertive: Function, subscribe: Function}}
 */
export function useAnnouncer() {
  const announcer = getAnnouncer()
  return {
    announce: (message, options) => rawAnnounce(message, options),
    polite: (message) => announcer.polite(message),
    assertive: (message) => announcer.assertive(message),
    subscribe: (fn) => announcer.subscribe(fn),
  }
}

/**
 * 焦点陷阱组合式封装：把 ref 与响应式开关接到 createFocusTrap 上。
 *
 * @param {import('vue').Ref<Element|null>} elRef 容器 ref
 * @param {import('vue').Ref<boolean>|boolean} isActive 是否激活（可为 ref）
 * @param {object} [options] 透传给 createFocusTrap
 * @returns {{activate: Function, deactivate: Function, trap: object|null}}
 */
export function useFocusTrap(elRef, isActive, options = {}) {
  let trap = null

  const ensure = () => {
    if (!trap && unref(elRef)) {
      trap = createFocusTrap(() => unref(elRef), options)
    }
    return trap
  }

  const activate = () => {
    const t = ensure()
    if (t && !t.active) t.activate()
  }
  const deactivate = () => {
    if (trap && trap.active) trap.deactivate()
  }

  onMounted(() => {
    if (unref(isActive)) activate()
  })

  // isActive 为 ref 时才需要 watch
  if (isActive && typeof isActive === 'object' && 'value' in isActive) {
    watch(
      () => unref(isActive),
      (active) => {
        if (active) activate()
        else deactivate()
      }
    )
  }

  onBeforeUnmount(() => {
    deactivate()
    trap = null
  })

  return {
    activate,
    deactivate,
    get trap() {
      return trap
    },
  }
}

/**
 * 路由变更播报（WCAG 4.1.3 状态消息 / 国标「页面有标题」）。
 * SPA 切换路由时页面不重载，读屏不会自动播报新标题，必须手动补。
 *
 * @param {import('vue-router').Router} router
 * @param {object} [options]
 * @param {string} [options.suffix=''] 播报后缀，如 '塑链'
 * @param {(to: any) => string} [options.resolveTitle] 自定义标题解析
 * @returns {() => void} 取消监听
 */
export function useRouteAnnouncer(router, options = {}) {
  if (!router || typeof router.afterEach !== 'function') return () => {}
  const announcer = getAnnouncer()
  const suffix = options.suffix || ''
  const resolveTitle =
    options.resolveTitle ||
    ((to) => {
      const meta = (to && to.meta) || {}
      return (
        (meta.titleKey ? translate(meta.titleKey) : meta.title) ||
        (to && to.name) ||
        (to && to.path) ||
        ''
      )
    })

  return router.afterEach((to) => {
    const title = String(resolveTitle(to) || '').trim()
    if (!title) return
    const text = suffix ? `${title} - ${suffix}` : title
    if (hasDOM()) {
      // 同步 document.title，读屏与浏览器历史都受益
      document.title = text
    }
    announcer.polite(translate('a11y.route_entered', { title }))
  })
}

/**
 * 稳定唯一 ID（对齐 vue-a11y-utils 的 useId），用于 aria-labelledby 关联。
 * @param {string} [prefix]
 * @returns {string}
 */
export function useId(prefix) {
  return rawUseId(prefix)
}

/**
 * 用户是否偏好减弱动效（WCAG 2.3.3）。
 * 无 DOM 或不支持 matchMedia 时返回 false，绝不阻断。
 *
 * UX-7 起改为委托 utils/a11yPrefs 的同一份探测实现，避免两处逻辑漂移；
 * 语义与返回值保持完全兼容。
 * @returns {boolean}
 */
export function prefersReducedMotion() {
  if (!hasDOM()) return false
  return detectSystemReducedMotion()
}

/**
 * UX-7 适老化偏好（字号档位 + 动效强度）的响应式封装。
 *
 * 直接把 utils/a11yPrefs 的订阅通道接到一个 ref 上，
 * 组件里 `const { profile, reducedMotion } = useA11yPrefs()` 即可响应式使用。
 *
 * @returns {object} 响应式偏好与操作方法
 */
export function useA11yPrefs() {
  const snapshot = ref(getA11yPrefs())
  const sync = () => {
    snapshot.value = getA11yPrefs()
  }
  const unsubscribe = subscribeA11yPrefs(sync)

  // 组件外调用（store / 普通函数）时没有实例，直接调 onBeforeUnmount 会打警告。
  // 用 getCurrentInstance 判一下：没实例就交给调用方用返回的 unsubscribe 自行释放。
  if (getCurrentInstance()) {
    onBeforeUnmount(() => unsubscribe())
  }

  return {
    /** 完整快照（响应式） */
    prefs: snapshot,
    profile: computed(() => snapshot.value.profile),
    motion: computed(() => snapshot.value.motion),
    resolvedMotion: computed(() => snapshot.value.resolvedMotion),
    reducedMotion: computed(() => snapshot.value.reducedMotion),
    scales: computed(() => snapshot.value.scales),
    profiles: PROFILES,
    motionModes: MOTION_MODES,
    setProfile: (p) => {
      rawSetProfile(p)
      sync()
    },
    setMotion: (m) => {
      rawSetMotion(m)
      sync()
    },
    cycleProfile: () => {
      rawCycleProfile()
      sync()
    },
    scale: (scene) => sceneScale(scene, snapshot.value.profile),
    unsubscribe,
  }
}

export default {
  useAnnouncer,
  useFocusTrap,
  useRouteAnnouncer,
  useId,
  prefersReducedMotion,
  useA11yPrefs,
}
