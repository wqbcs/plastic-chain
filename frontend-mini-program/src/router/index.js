import { createRouter, createWebHistory } from 'vue-router'

/**
 * 路由表 — 与 backend/app.go 的 gin 路由及 api_spec.md 前端入口保持一致。
 * 采用懒加载（code-splitting），配合 App.vue 的 router.onError 兜底异步
 * 组件加载失败，避免整页白屏。
 *
 * OP-1 ①（分包预加载）：每条路由标注 meta.subpackage（core=主包，其余为分包），
 * 并在进入「预加载源页面」时利用 requestIdleCallback 提前拉取分包 chunk，
 * 等价于小程序 preloadRule，降低后续跳转的首屏等待。
 */

// 命名懒加载导入，便于预加载阶段直接触发其 import() 以填充浏览器缓存。
const HomeView = () => import('@/pages/Home.vue')
const LoginView = () => import('@/pages/Login.vue')
const AICaptureView = () => import('@/pages/AICapture.vue')
const MallView = () => import('@/pages/Mall.vue')
const TraceView = () => import('@/pages/Trace.vue')
const LeaderboardView = () => import('@/pages/Leaderboard.vue')
const ChallengesView = () => import('@/pages/Challenges.vue')
const TeamLeaderView = () => import('@/pages/TeamLeaderboard.vue')
const TeamDetailView = () => import('@/pages/TeamDetail.vue')
const GamificationCenterView = () => import('@/pages/GamificationCenter.vue')
const CertificateView = () => import('@/pages/CertificateView.vue')
const MapNearbyView = () => import('@/pages/MapNearby.vue')
const LeagueView = () => import('@/pages/League.vue')
const DashboardView = () => import('@/pages/Dashboard.vue')
const NotificationCenterView = () => import('@/pages/NotificationCenter.vue')
const NotificationSettingsView = () => import('@/pages/NotificationSettings.vue')
const VerifierHomeView = () => import('@/pages/VerifierHome.vue')
const VerifyScanView = () => import('@/pages/VerifyScan.vue')
const VerifyStockView = () => import('@/pages/VerifyStock.vue')
const VerifyReportView = () => import('@/pages/VerifyReport.vue')
const PointsLedgerView = () => import('@/pages/PointsLedger.vue')
const DPPScanView = () => import('@/pages/DPPScan.vue')
const CarbonHubView = () => import('@/pages/CarbonHub/CarbonHub.vue')
const EnterpriseCarbonView = () => import('@/pages/EnterpriseCarbon/EnterpriseCarbon.vue')
const SaaSDashboardView = () => import('@/pages/SaaSDashboard/SaaSDashboard.vue')
const SubscriptionView = () => import('@/pages/Subscription/Subscription.vue')
const MyImpactView = () => import('@/pages/MyImpact.vue')

const routes = [
  {
    path: '/',
    name: 'home',
    component: HomeView,
    meta: { title: '塑链 · 循环再生', subpackage: 'core' },
  },
  {
    path: '/ai',
    name: 'ai',
    component: AICaptureView,
    meta: { title: 'AI 回收', subpackage: 'ai', requiresAuth: true },
  },
  {
    path: '/mall',
    name: 'mall',
    component: MallView,
    meta: { title: '积分商城', subpackage: 'mall', requiresAuth: true },
  },
  {
    path: '/trace',
    name: 'trace',
    component: TraceView,
    meta: { title: '溯源查询', subpackage: 'trace' },
  },
  {
    path: '/leaderboard',
    name: 'leaderboard',
    component: LeaderboardView,
    meta: { title: '排行榜', subpackage: 'leaderboard' },
  },
  {
    path: '/challenges',
    name: 'challenges',
    component: ChallengesView,
    meta: { title: '挑战', subpackage: 'social' },
  },
  {
    path: '/team-leaderboard',
    name: 'team-leaderboard',
    component: TeamLeaderView,
    meta: { title: '团队榜', subpackage: 'leaderboard' },
  },
  {
    path: '/team-detail/:id',
    name: 'team-detail',
    component: TeamDetailView,
    meta: { title: '团队详情', subpackage: 'leaderboard' },
  },
  {
    path: '/gamification',
    name: 'gamification',
    component: GamificationCenterView,
    meta: { title: '游戏化中心', subpackage: 'social', requiresAuth: true },
  },
  {
    path: '/certificate/:cert_no?',
    name: 'certificate',
    component: CertificateView,
    meta: { title: '碳减排证书', subpackage: 'cert', requiresAuth: true },
  },
  {
    path: '/map-nearby',
    name: 'map-nearby',
    component: MapNearbyView,
    meta: { title: '附近回收点', subpackage: 'map' },
  },
  {
    path: '/league',
    name: 'league',
    component: LeagueView,
    meta: { title: '跨校联赛', subpackage: 'leaderboard', requiresAuth: true },
  },
  {
    path: '/dashboard',
    name: 'dashboard',
    component: DashboardView,
    meta: { title: '实时看板', subpackage: 'social', requiresAuth: true },
  },
  {
    path: '/login',
    name: 'login',
    component: LoginView,
    meta: { title: '登录', subpackage: 'core' },
  },
  {
    path: '/notification',
    name: 'notification',
    component: NotificationCenterView,
    meta: { title: '通知中心', subpackage: 'notify', requiresAuth: true },
  },
  {
    path: '/notification-settings',
    name: 'notification-settings',
    component: NotificationSettingsView,
    meta: { title: '通知订阅', subpackage: 'notify' },
  },
  {
    path: '/verifier',
    name: 'verifier',
    component: VerifierHomeView,
    meta: { title: '核验员工作台', subpackage: 'verifier', requiresAuth: true },
  },
  {
    path: '/verify-scan',
    name: 'verify-scan',
    component: VerifyScanView,
    meta: { title: '扫码核验', subpackage: 'verifier' },
  },
  {
    path: '/verify-stock',
    name: 'verify-stock',
    component: VerifyStockView,
    meta: { title: '登记库存', subpackage: 'verifier' },
  },
  {
    path: '/verify-report',
    name: 'verify-report',
    component: VerifyReportView,
    meta: { title: '异常上报', subpackage: 'verifier' },
  },
  {
    path: '/points-ledger',
    name: 'points-ledger',
    component: PointsLedgerView,
    meta: { title: '积分流水', subpackage: 'core' },
  },
  {
    // R17 旗舰：C 端消费者扫码验证数字产品护照。
    // 公开路由（不进 AUTH_REQUIRED）——消费者扫码免登录只读验证。
    path: '/dpp-scan',
    name: 'dpp-scan',
    component: DPPScanView,
    meta: { title: '数字产品护照', subpackage: 'dpp' },
  },
  {
    path: '/carbon-hub',
    name: 'carbon-hub',
    component: CarbonHubView,
    meta: { title: '碳普惠平台', subpackage: 'carbon', requiresAuth: true },
  },
  {
    path: '/enterprise-carbon',
    name: 'enterprise-carbon',
    component: EnterpriseCarbonView,
    meta: { title: '企业碳资产', subpackage: 'carbon', requiresAuth: true },
  },
  {
    path: '/saas',
    name: 'saas',
    component: SaaSDashboardView,
    meta: { title: 'SaaS管理', subpackage: 'saas', requiresAuth: true },
  },
  {
    path: '/subscription',
    name: 'subscription',
    component: SubscriptionView,
    meta: { title: '订阅管理', subpackage: 'saas', requiresAuth: true },
  },
  {
    // F5 个人影响面板（用户级可分享/可审计影响）。
    path: '/my-impact',
    name: 'my-impact',
    component: MyImpactView,
    meta: { title: '我的影响', subpackage: 'social', requiresAuth: true },
  },
  // 兜底：未知路径回到首页
  { path: '/:pathMatch(.*)*', redirect: '/' },
]

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes,
  scrollBehavior() {
    return { top: 0 }
  },
})

// 分包预加载规则（对应 app.json 的 preloadRule）：
// 进入源页面时，空闲期提前拉取目标分包的 chunk（仅触发 import，不参与渲染）。
const PREFETCH_RULES = {
  home: [MallView, LeaderboardView, DPPScanView, CarbonHubView, EnterpriseCarbonView, SaaSDashboardView],
  leaderboard: [TeamLeaderView, TeamDetailView],
  gamification: [CertificateView],
}

function schedulePrefetch(views) {
  if (!Array.isArray(views) || views.length === 0) return
  const run = () => {
    for (const importer of views) {
      try {
        // 触发动态导入以填充浏览器 HTTP 缓存；失败静默（不影响当前页）
        Promise.resolve(importer()).catch(() => {})
      } catch (e) {
        /* noop */
      }
    }
  }
  // 优先 requestIdleCallback，回退 setTimeout(0)
  if (typeof window !== 'undefined' && typeof window.requestIdleCallback === 'function') {
    window.requestIdleCallback(run, { timeout: 2000 })
  } else {
    setTimeout(run, 0)
  }
}

router.afterEach((to) => {
  const title = to.meta && to.meta.title
  if (title) {
    if (typeof wx !== 'undefined' && wx && typeof wx.setNavigationBarTitle === 'function') {
      wx.setNavigationBarTitle({ title })
    } else if (typeof document !== 'undefined') {
      document.title = title
    }
  }
  // 进入源页面时预加载相关分包
  const name = to.name
  if (name && PREFETCH_RULES[name]) schedulePrefetch(PREFETCH_RULES[name])
})

// SEC-3：路由守卫 — 受保护路径需登录态
const AUTH_REQUIRED = [
  '/ai',
  '/mall',
  '/certificate',
  '/team',
  '/gamification',
  '/dashboard',
  '/notifications',
  '/verifier',
  '/league',
  '/points-ledger',
  '/carbon-hub',
  '/enterprise-carbon',
  '/saas',
  '/my-impact',
]

/**
 * P0-4：登录态判定不再读本地存储。
 *
 * access token 只在内存里，硬刷新后为空 —— 直接判 false 会把已登录用户误踢到
 * 登录页。所以先 `await api.bootstrap()`：它用 HttpOnly Cookie 静默换发一次
 * access token（幂等 + 并发去重，整个会话只会真正打一次网络）。
 */
async function isAuthenticated() {
  try {
    const { default: api } = await import('@/api')
    await api.bootstrap()
    return api.isLoggedIn()
  } catch (e) {
    return false
  }
}

router.beforeEach(async (to, from, next) => {
  const requiresAuth = AUTH_REQUIRED.some((p) => to.path.startsWith(p))
  if (requiresAuth && !(await isAuthenticated())) {
    next({ path: '/login', query: { redirect: to.fullPath } })
  } else {
    next()
  }
})

export default router
