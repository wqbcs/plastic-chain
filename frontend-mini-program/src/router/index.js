import { createRouter, createWebHistory } from 'vue-router'
import { translate } from '@/locale/i18n'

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
const ExchangeOrdersView = () => import('@/pages/ExchangeOrders.vue')
const ShareCodeView = () => import('@/pages/ShareCode/ShareCode.vue')
const TraceView = () => import('@/pages/Trace.vue')
const LeaderboardView = () => import('@/pages/Leaderboard.vue')
const ChallengesView = () => import('@/pages/Challenges.vue')
const TeamLeaderView = () => import('@/pages/TeamLeaderboard.vue')
const TeamDetailView = () => import('@/pages/TeamDetail.vue')
const GamificationCenterView = () => import('@/pages/GamificationCenter.vue')
const PlanetUnlockView = () => import('@/pages/PlanetUnlock/PlanetUnlock.vue')
const CertificateView = () => import('@/pages/CertificateView.vue')
const CertificateCenterView = () => import('@/pages/CertificateCenter/CertificateCenter.vue')
const MapNearbyView = () => import('@/pages/MapNearby.vue')
const LeagueView = () => import('@/pages/League.vue')
const DashboardView = () => import('@/pages/Dashboard.vue')
const NotificationCenterView = () => import('@/pages/NotificationCenter.vue')
const NotificationSettingsView = () => import('@/pages/NotificationSettings.vue')
const VerifierHomeView = () => import('@/pages/VerifierHome.vue')
const VerifyScanView = () => import('@/pages/VerifyScan.vue')
const VerifyStockView = () => import('@/pages/VerifyStock.vue')
const VerifyPendingView = () => import('@/pages/VerifyPending.vue')
const VerifyReportView = () => import('@/pages/VerifyReport.vue')
const PointsLedgerView = () => import('@/pages/PointsLedger.vue')
// 投递记录：投递之后到核验之间的「真空期」此前没有任何界面能看到，
// 用户只能靠余额变化猜自己的货到哪一步了。
const MyDeliveriesView = () => import('@/pages/MyDeliveries.vue')
const MyAppealsView = () => import('@/pages/MyAppeals.vue')
const UserProfileView = () => import('@/pages/UserProfile/UserProfile.vue')
const DPPScanView = () => import('@/pages/DPPScan.vue')
const MyImpactView = () => import('@/pages/MyImpact.vue')
const CarbonMethodView = () => import('@/pages/CarbonMethod.vue')
const SharedCarbonView = () => import('@/pages/SharedCarbon.vue')
const TaskCenterView = () => import('@/pages/TaskCenter/TaskCenter.vue')

const routes = [
  {
    path: '/',
    name: 'home',
    component: HomeView,
    meta: { titleKey: 'route.home', subpackage: 'core' },
  },
  {
    path: '/ai',
    name: 'ai',
    component: AICaptureView,
    meta: { titleKey: 'route.ai_capture', subpackage: 'ai', requiresAuth: true },
  },
  {
    path: '/mall',
    name: 'mall',
    component: MallView,
    meta: { titleKey: 'route.mall', subpackage: 'mall', requiresAuth: true },
  },
  {
    // 我的兑换订单：复用 GET /exchange-orders 与 POST /exchange-orders/:id/cancel。
    path: '/exchange-orders',
    name: 'exchange-orders',
    component: ExchangeOrdersView,
    meta: { titleKey: 'route.exchange_orders', subpackage: 'mall', requiresAuth: true },
  },
  {
    // 邀请分享（GET /invite/stats + 邀请码复制/海报）。页面完整实现过，
    // 但一直没有任何入口——邀请是唯一的自发增长渠道，不能只留在抽屉里复制码。
    path: '/share',
    name: 'share',
    component: ShareCodeView,
    meta: { titleKey: 'route.share', subpackage: 'core', requiresAuth: true },
  },
  {
    path: '/trace',
    name: 'trace',
    component: TraceView,
    meta: { titleKey: 'route.trace', subpackage: 'trace' },
  },
  {
    path: '/leaderboard',
    name: 'leaderboard',
    component: LeaderboardView,
    meta: { titleKey: 'route.leaderboard', subpackage: 'leaderboard' },
  },
  {
    path: '/challenges',
    name: 'challenges',
    component: ChallengesView,
    meta: { titleKey: 'route.challenges', subpackage: 'social' },
  },
  {
    path: '/team-leaderboard',
    name: 'team-leaderboard',
    component: TeamLeaderView,
    meta: { titleKey: 'route.team_leaderboard', subpackage: 'leaderboard', requiresAuth: true },
  },
  {
    path: '/team-detail/:id',
    name: 'team-detail',
    component: TeamDetailView,
    meta: { titleKey: 'route.team_detail', subpackage: 'leaderboard', requiresAuth: true },
  },
  {
    path: '/gamification',
    name: 'gamification',
    component: GamificationCenterView,
    meta: { titleKey: 'route.gamification', subpackage: 'social', requiresAuth: true },
  },
  {
    // 星球解锁（GET /planets）。页面已实现但从未被路由引用；首页「星球解锁」
    // 卡片此前指向游戏化中心，与"按减碳解锁星球"的文案并不一致。
    path: '/planets',
    name: 'planets',
    component: PlanetUnlockView,
    meta: { titleKey: 'route.planets', subpackage: 'social', requiresAuth: true },
  },
  {
    path: '/certificate/:cert_no?',
    name: 'certificate',
    component: CertificateView,
    meta: { titleKey: 'route.certificate', subpackage: 'cert', requiresAuth: true },
  },
  {
    // 证书中心（列表 + 筛选 + 签发）。页面早已实现，但从未被路由引用；
    // /certificate 是"按证书编号出图"的单张详情，直接进会因为没有 cert_no
    // 而拿不到数据，所以入口必须指向列表页。
    path: '/certificates',
    name: 'certificates',
    component: CertificateCenterView,
    meta: { titleKey: 'route.certificates', subpackage: 'cert', requiresAuth: true },
  },
  {
    path: '/map-nearby',
    name: 'map-nearby',
    component: MapNearbyView,
    meta: { titleKey: 'route.map_nearby', subpackage: 'map' },
  },
  {
    // CO-5 碳核算口径：公开可读，不要求登录 —— 用户在投递记录里看到「减碳 3.4 kg」
    // 想核对算法时，不该先被弹一次登录。
    path: '/carbon-method',
    name: 'carbon-method',
    component: CarbonMethodView,
    meta: { titleKey: 'route.carbon_method', subpackage: 'impact' },
  },
  {
    // S-04 碳分享落地页：令牌在路径里就是凭证，任何人拿到链接都能读。
    // 这里绝不能加 requiresAuth —— 扫码的人不是本平台用户。
    path: '/share/carbon/:token',
    name: 'shared-carbon',
    component: SharedCarbonView,
    meta: { titleKey: 'route.shared_carbon', subpackage: 'impact' },
  },
  {
    path: '/league',
    name: 'league',
    component: LeagueView,
    meta: { titleKey: 'route.league', subpackage: 'leaderboard', requiresAuth: true },
  },
  {
    path: '/dashboard',
    name: 'dashboard',
    component: DashboardView,
    meta: { titleKey: 'route.dashboard', subpackage: 'social', requiresAuth: true },
  },
  {
    path: '/login',
    name: 'login',
    component: LoginView,
    meta: { titleKey: 'route.login', subpackage: 'core' },
  },
  {
    path: '/notification',
    name: 'notification',
    component: NotificationCenterView,
    meta: { titleKey: 'route.notification', subpackage: 'notify', requiresAuth: true },
  },
  {
    path: '/notification-settings',
    name: 'notification-settings',
    component: NotificationSettingsView,
    meta: { titleKey: 'route.notification_settings', subpackage: 'notify' },
  },
  {
    path: '/verifier',
    name: 'verifier',
    component: VerifierHomeView,
    // 刻意**不加** requiresAuth：这是回收员（M 端）入口，跟 C 端用户登录态无关。
    // 页面自身按 store.isLoggedIn() 决定显示登录表单还是工作台。
    // 曾经这里带 requiresAuth，导致未登录 C 端的回收员被踢到 C 端「塑链登录」页，
    // 永远到不了自己的登录框 —— 一个只在真实点击时才暴露的入口断层。
    meta: { titleKey: 'route.verifier', subpackage: 'verifier' },
  },
  {
    path: '/verify-scan',
    name: 'verify-scan',
    component: VerifyScanView,
    meta: { titleKey: 'route.verify_scan', subpackage: 'verifier', requiresVerifier: true },
  },
  {
    path: '/verify-stock',
    name: 'verify-stock',
    component: VerifyStockView,
    meta: { titleKey: 'route.verify_stock', subpackage: 'verifier', requiresVerifier: true },
  },
  {
    path: '/verify-pending',
    name: 'verify-pending',
    component: VerifyPendingView,
    meta: { titleKey: 'route.verify_pending', subpackage: 'verifier', requiresVerifier: true },
  },
  {
    path: '/verify-report',
    name: 'verify-report',
    component: VerifyReportView,
    meta: { titleKey: 'route.verify_report', subpackage: 'verifier', requiresVerifier: true },
  },
  {
    path: '/points-ledger',
    name: 'points-ledger',
    component: PointsLedgerView,
    meta: { titleKey: 'route.points_ledger', subpackage: 'core', requiresAuth: true },
  },
  {
    // 投递记录：待核验（核销码还在有效期内）/ 已核验（实得积分）/ 已拒绝（原因）。
    // requiresAuth 是硬条件——这是「我的」数据，未登录看不到。
    path: '/my-deliveries',
    name: 'my-deliveries',
    component: MyDeliveriesView,
    meta: { titleKey: 'route.my_deliveries', subpackage: 'core', requiresAuth: true },
  },
  {
    // FE-10 争议申诉：驳回订单可提交复核，历史工单与裁决结论仅本人可见。
    path: '/appeals',
    name: 'appeals',
    component: MyAppealsView,
    meta: { titleKey: 'route.appeals', subpackage: 'core', requiresAuth: true },
  },
  {
    // 个人主页：徽章 / 里程碑 / 无障碍偏好。页面早已实现但一直没有路由与入口，
    // 这次补上路由，入口由 @/config/homeMenu 提供。
    path: '/profile',
    name: 'profile',
    component: UserProfileView,
    meta: { titleKey: 'route.profile', subpackage: 'core', requiresAuth: true },
  },
  {
    // R17 旗舰：C 端消费者扫码验证数字产品护照。
    // 公开路由（meta 不声明 requiresAuth）——消费者扫码免登录只读验证。
    path: '/dpp-scan/:batch?',
    name: 'dpp-scan',
    component: DPPScanView,
    meta: { titleKey: 'route.dpp_scan', subpackage: 'dpp' },
  },
  {
    // F5 个人影响面板（用户级可分享/可审计影响）。
    path: '/my-impact',
    name: 'my-impact',
    component: MyImpactView,
    meta: { titleKey: 'route.my_impact', subpackage: 'social', requiresAuth: true },
  },
  {
    // R18 任务中心：页面早已实现但一直没有路由与入口（典型「做完了没接通」）。
    // 进度来自 GET /tasks/progress（服务端按核销事件派生），领取为
    // POST /tasks/:id/claim（与积分流水同事务）。
    path: '/tasks',
    name: 'tasks',
    component: TaskCenterView,
    meta: { titleKey: 'route.tasks', subpackage: 'social', requiresAuth: true },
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
  home: [MallView, LeaderboardView, DPPScanView, UserProfileView],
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
  // 优先按 i18n 键解析；未迁移的路由仍可回落到字面量 title
  const title = to.meta && (to.meta.titleKey ? translate(to.meta.titleKey) : to.meta.title)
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

// SEC-3：路由守卫 — 受保护页面必须登录（由各路由的 meta.requiresAuth 声明）。
//
// 历史实现用路径前缀白名单判断，且写的是 '/notifications'（实际路由是
// '/notification'），导致通知中心其实从未被保护；前缀匹配还会误伤
// '/notification-settings' 这类公开页。改为读 meta 后，"哪些页面要登录"
// 与路由定义在同一处声明，不会再出现清单漂移。
//
// P0-4：登录态判定不读本地存储。access token 只在内存里，硬刷新后为空 ——
// 直接判 false 会把已登录用户误踢到登录页。所以先 `await api.bootstrap()`：
// 它用 HttpOnly Cookie 静默换发一次 access token（幂等 + 并发去重）。
async function isAuthenticated() {
  try {
    const { default: api } = await import('@/api')
    await api.bootstrap()
    return api.isLoggedIn()
  } catch (e) {
    return false
  }
}

// 核验员（M 端）登录态：同步读取，不依赖 C 端 bootstrap。
// 令牌只存在 verifier_session 缓存里（见 utils/verifierToken.js）。
async function isVerifierLoggedIn() {
  try {
    const { getVerifierToken } = await import('@/utils/verifierToken')
    return Boolean(getVerifierToken())
  } catch (e) {
    return false
  }
}

router.beforeEach(async (to, from, next) => {
  const requiresVerifier = to.matched.some((r) => r.meta && r.meta.requiresVerifier)
  if (requiresVerifier && !(await isVerifierLoggedIn())) {
    next({ path: '/verifier', query: { redirect: to.fullPath } })
    return
  }
  const requiresAuth = to.matched.some((r) => r.meta && r.meta.requiresAuth)
  if (requiresAuth && !(await isAuthenticated())) {
    next({ path: '/login', query: { redirect: to.fullPath } })
  } else {
    next()
  }
})

export default router
