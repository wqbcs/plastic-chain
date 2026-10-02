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
vi.mock('vant', () => ({
  __esModule: true,
  Toast: {
    install: vi.fn(),
    success: vi.fn(),
    error: vi.fn(),
    warn: vi.fn()
  },
  LoadingBar: {
    start: vi.fn(),
    finish: vi.fn(),
    error: vi.fn()
  },
  NavBar: vi(({ title }) => `<div class="van-nav-bar">${title}</div>`),
  Button: vi(({ children }) => `<button>${children}</button>`),
  Card: vi(({ title }) => `<div>${title}</div>`),
  Badge: vi(({ content }) => `<span>{content}</span>`)
}))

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
      plasticScan: vi.fn(),
      submitRecyclingOrder: vi.fn(),
      getMallProducts: vi.fn(),
      listExchangeItems: vi.fn(),
      createExchangeOrder: vi.fn(),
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
    plasticScan: vi.fn(),
    submitRecyclingOrder: vi.fn(),
    getMallProducts: vi.fn(),
    listExchangeItems: vi.fn(),
    createExchangeOrder: vi.fn(),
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