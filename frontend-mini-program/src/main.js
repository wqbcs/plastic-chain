import { createApp } from 'vue'
import { createPinia } from 'pinia'
import { createRouter, createWebHistory } from 'vue-router'
import Vant from 'vant'
import 'vant/lib/index.css'
import App from './App.vue'
import router from './router'
import { captureError } from '@/utils/errorBoundary'
import { initRUM, reportError } from '@/utils/rum'
import { safeHtmlDirective, safeLinkDirective } from '@/utils/sanitize'
import { installA11y } from '@/utils/a11y'
import { initA11yPrefs } from '@/utils/a11yPrefs'
import { installI18n } from '@/locale/i18n'
import lazyDirective from '@/directives/lazy'
import throttleDirective from '@/directives/throttle'
import debounceDirective from '@/directives/debounce'

const app = createApp(App)

// —— Pinia 必须先于任何 Store 消费者安装 ——
// installI18n / installA11y 等插件在安装期就会调用 useXxxStore()，
// 而 Pinia 的 useStore() 要求当前有 active pinia；顺序颠倒会直接抛
// "getActivePinia() was called but there was no active Pinia" 并白屏。
const pinia = createPinia()
app.use(pinia)

// —— Vant 4 全量注册 ——
// 之前只有 Toast / showLoadingToast 等「函数式」入口从 vant 引入，组件本身
// 从未 app.use 过：<van-icon>、<van-nav-bar> 等全部落到「未知组件」，
// 控制台持续输出 "Failed to resolve component: van-icon"，图标也不渲染。
// 组件与样式一起注册，才能让 van-* 真正是可用的组件而不是空壳自定义元素。
app.use(Vant)

// —— XSS 防御指令（OWASP A03:2021）—— 富文本/用户 URL 一律走净化出口，
// 让「随手写 v-html / :href」也无法引入未净化的用户内容。
app.directive('safe-html', safeHtmlDirective)
app.directive('safe-link', safeLinkDirective)

// —— UX-6 无障碍（WCAG 2.1 AA / GB-T 45395-2025）——
// 注册 v-a11y-label / v-a11y-trap-focus / v-a11y-focus-return /
// v-a11y-skip-link / v-a11y-autofocus，并预挂 aria-live 播报区域。
// 零依赖实现，无 DOM 运行时（小程序逻辑层）自动降级为 no-op。
app.use(installA11y)

// —— i18n 多语言支持 ——
// 注入 $t / $locale / $setLocale 全局方法，自动探测并应用系统语言。
app.use(installI18n)

// —— 性能优化指令 ——
// v-lazy: 图片懒加载（Intersection Observer）
// v-throttle: 节流指令（滚动/触摸优化）
// v-debounce: 防抖指令（输入优化）
app.directive('lazy', lazyDirective.lazy)
app.directive('throttle', throttleDirective)
app.directive('debounce', debounceDirective)

// —— UX-7 适老化（字号档位 + 动效强度）——
// 必须在 mount 之前跑：先把 --fs-scale / --motion-scale 下发到 :root，
// 首屏就按用户偏好渲染，避免「先小后大」的闪跳（FOUC）。
// 优先级：用户持久化选择 > 系统字号探测 > 标准档。
initA11yPrefs()

// —— 全局错误边界（等价于小程序 App.onError）——
// 1) Vue 渲染 / 生命周期异常统一捕获，避免整页白屏
app.config.errorHandler = (err, instance, info) => {
  captureError(err, { phase: 'vue-error-handler', info })
}
// 仅记录开发期警告，不阻断主流程
app.config.warnHandler = (msg, instance, trace) => {
  // eslint-disable-next-line no-console
  console.warn('[Vue warn]', msg, trace)
}

// 2) 浏览器全局未捕获异常 / Promise 拒绝（等价于 App.onError）
if (typeof window !== 'undefined') {
  window.addEventListener('error', (event) => {
    captureError(event.error || event.message, { phase: 'window.error' })
  })
  window.addEventListener('unhandledrejection', (event) => {
    captureError(event.reason, { phase: 'unhandledrejection' })
  })
}
// 3) 小程序原生全局错误钩子
if (typeof wx !== 'undefined' && wx && typeof wx.onError === 'function') {
  wx.onError((err) => captureError(err, { phase: 'wx.onError' }))
}

// 4) RUM 全量异常上报（OP-1 ⑤）：将全局未捕获异常也汇入 RUM 通道
if (typeof window !== 'undefined') {
  window.addEventListener('error', (event) => {
    reportError(event.error || event.message, { phase: 'window.error' })
  })
  window.addEventListener('unhandledrejection', (event) => {
    reportError(event.reason, { phase: 'unhandledrejection' })
  })
}
// 初始化 RUM（核心指标采集 + 卸载前 flush；无端点则仅本地缓冲，绝不阻断）
initRUM()

app.use(router, { mode: 'history', base: import.meta.env.BASE_URL })
app.mount('#app')

export default app
