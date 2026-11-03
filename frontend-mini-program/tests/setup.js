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
  return {
    __esModule: true,
    // main.js 会 app.use(Vant)；mock 里必须有可 install 的默认导出，
    // 否则启动冒烟测试会因 undefined.install 直接失败（与真实启动顺序无关）。
    default: { install: noop },
    Toast,
    showLoadingToast: noop,
    closeToast: noop,
    showToast: noop,
    Dialog: {
      alert: () => Promise.resolve(),
      confirm: () => Promise.resolve(),
    },
    showConfirmDialog: () => Promise.resolve(),
    LoadingBar,
  }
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