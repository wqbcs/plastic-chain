// Vitest test setup file - global mocks and configuration
import { vi } from 'vitest'

// Before/After hooks for test isolation
beforeEach(() => {
  vi.clearAllMocks()
})

afterEach(() => {
  vi.resetAllMocks()
})

// 全局 mock Vant 组件 - Vitest风格
// 注意：mock 工厂会被 hoist 到文件顶部，工厂内不能安全依赖外层 import 的 vi，
// 因此这里统一用无副作用的普通函数；需要断言的用例请自行在测试文件里局部 mock。
vi.mock('vant', () => {
  const noop = () => {}
  const Toast = Object.assign(noop, {
    install: noop,
    success: noop,
    error: noop,
    warn: noop,
  })
  const LoadingBar = { start: noop, finish: noop, error: noop }
  // Vant 已改成按需注册（src/plugins/vant.js 里逐个具名 import 组件）。
  // 这里不能把组件一个个抄一遍：抄漏一个，启动冒烟测试就会报
  // "No "Xxx" export is defined on the "vant" mock"，而真实原因跟被测逻辑无关。
  // 所以用 Proxy 兜底——未知具名导出统一给一个「可 install 的空组件」。
  const stub = (name) => ({ name, install: noop, render: noop, props: {} })
  const base = {
    __esModule: true,
    // main.js 会 app.use(某个组件)；mock 里必须有可 install 的导出，
    // 否则启动冒烟测试会因 undefined.install 直接失败（与真实启动顺序无关）。
    default: { install: noop },
    Toast,
    showLoadingToast: noop,
    closeToast: noop,
    showToast: noop,
    showSuccessToast: noop,
    showFailToast: noop,
    // Dialog 既是函数式 API（Dialog.alert）也是组件（按需注册时会 app.use(Dialog)），
    // 所以必须同时带 install，否则启动冒烟会刷一条 "A plugin must ... have install" 警告。
    Dialog: Object.assign(
      { alert: () => Promise.resolve(), confirm: () => Promise.resolve() },
      { install: noop }
    ),
    showConfirmDialog: () => Promise.resolve(),
    LoadingBar,
  }
  return new Proxy(base, {
    get(target, key) {
      if (key in target) return target[key]
      // 别把它伪装成 thenable / 字符串标签，否则 await 与断言会误判
      if (typeof key !== 'string' || key === 'then' || key === 'constructor') return undefined
      return stub(key)
    },
    has: () => true,
  })
})

// mock useRouter 钩子 - Vitest风格（同时导出 createRouter/createMemoryHistory 供 mount 时使用）
vi.mock('vue-router', () => {
  const actual = vi.importActual('vue-router')
  return {
    __esModule: true,
    ...actual,
    useRouter: vi.fn(() => ({
      push: vi.fn(),
      replace: vi.fn(),
      go: vi.fn(),
    })),
    useRoute: vi.fn(() => ({ params: {}, query: {} })),
  }
})

// Provide API methods to component context - unified mock for all pages
vi.mock('@/api', () => {
  const mockRequest = vi.fn()
  return {
    __esModule: true,
    default: {
      // 业务 API 方法
      getUserMe: vi.fn(),
      getRecentFeed: vi.fn(),
      authToken: vi.fn(),
      refreshToken: vi.fn(),
      logout: vi.fn(),
      recognizeMaterial: vi.fn(),
      recognizeImage: vi.fn(),
      previewRecyclingOrder: vi.fn(),
      wechatLogin: vi.fn(),
      plasticScan: vi.fn(),
      submitRecyclingOrder: vi.fn(),
      getMallProducts: vi.fn(),
      listExchangeItems: vi.fn(),
      createExchangeOrder: vi.fn(),
      listExchangeOrders: vi.fn(),
      cancelExchangeOrder: vi.fn(),
      getExchangeItem: vi.fn(),
      getRecoveryPoints: vi.fn(),
      getSourceProduct: vi.fn(),
      generateSharePoster: vi.fn(),
      verifyScanActivity: vi.fn(),
      scanQRCode: vi.fn(),
      getLeaderboard: vi.fn(),
      getChallenges: vi.fn(),
      getChallengeProgress: vi.fn(),
      getBadges: vi.fn(),
      bindInvite: vi.fn(),
      getInviteStats: vi.fn(),
      getCarbonAccount: vi.fn(),
      markOnboarded: vi.fn(),
      // 工具方法：isLoggedIn 是同步判断（src/api/index.ts），页面用它区分
      // 「没登录」与「积分不足」。mock 里漏了它，调用会抛 TypeError，
      // 整个 init() 前半段被跳过 —— 表现成「余额永远是 0」，看着像页面 bug。
      isLoggedIn: vi.fn(() => false),
      // 底层请求方法（requestWithRetry 依赖）
      request: mockRequest,
    },
    // 具名导出（兼容 import { getUserMe } from '@/api' 风格）
    getUserMe: vi.fn(),
    getRecentFeed: vi.fn(),
    authToken: vi.fn(),
    refreshToken: vi.fn(),
    logout: vi.fn(),
    recognizeMaterial: vi.fn(),
    recognizeImage: vi.fn(),
    previewRecyclingOrder: vi.fn(),
    wechatLogin: vi.fn(),
    plasticScan: vi.fn(),
    submitRecyclingOrder: vi.fn(),
    getMallProducts: vi.fn(),
    listExchangeItems: vi.fn(),
    createExchangeOrder: vi.fn(),
    listExchangeOrders: vi.fn(),
    cancelExchangeOrder: vi.fn(),
    getExchangeItem: vi.fn(),
    getRecoveryPoints: vi.fn(),
    getSourceProduct: vi.fn(),
    generateSharePoster: vi.fn(),
    verifyScanActivity: vi.fn(),
    scanQRCode: vi.fn(),
    getLeaderboard: vi.fn(),
    getChallenges: vi.fn(),
    getChallengeProgress: vi.fn(),
    getBadges: vi.fn(),
    bindInvite: vi.fn(),
    getInviteStats: vi.fn(),
    getCarbonAccount: vi.fn(),
    markOnboarded: vi.fn(),
    request: mockRequest,
  }
})