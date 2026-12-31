import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '@/store/auth'

const routes = [
  {
    path: '/login',
    name: 'login',
    component: () => import('@/views/LoginView.vue'),
    meta: { public: true },
  },
  {
    path: '/',
    component: () => import('@/layouts/AdminLayout.vue'),
    redirect: '/dashboard',
    children: [
      { path: 'dashboard', name: 'dashboard', component: () => import('@/views/DashboardView.vue'), meta: { title: '运营看板' } },
      { path: 'users', name: 'users', component: () => import('@/views/UserListView.vue'), meta: { title: '用户管理' } },
      { path: 'exchange-items', name: 'exchange-items', component: () => import('@/views/ExchangeItemView.vue'), meta: { title: '兑换商品' } },
      { path: 'recovery-points', name: 'recovery-points', component: () => import('@/views/RecoveryPointView.vue'), meta: { title: '回收点' } },
      { path: 'orders', name: 'orders', component: () => import('@/views/OrderListView.vue'), meta: { title: '兑换订单' } },
      { path: 'configs', name: 'configs', component: () => import('@/views/ConfigView.vue'), meta: { title: '系统配置' } },
      { path: 'team-manage', name: 'team-manage', component: () => import('@/views/TeamManage.vue'), meta: { title: '团队管理' } },
      { path: 'carbon-factors', name: 'carbon-factors', component: () => import('@/views/CarbonFactorView.vue'), meta: { title: '碳因子管理' } },
      { path: 'notification-broadcast', name: 'notification-broadcast', component: () => import('@/views/NotificationBroadcast.vue'), meta: { title: '通知群发' } },
      { path: 'verify-review', name: 'verify-review', component: () => import('@/views/VerifyReviewView.vue'), meta: { title: '核验审核' } },
      { path: 'bigscreen', name: 'bigscreen', component: () => import('@/views/BigScreenView.vue'), meta: { title: '实时大屏' } },
      { path: 'organization-manage', name: 'organization-manage', component: () => import('@/views/OrganizationManage.vue'), meta: { title: '组织管理' } },
      { path: 'contest-config', name: 'contest-config', component: () => import('@/views/ContestConfig.vue'), meta: { title: '赛事配置' } },
      { path: 'processing-shop-manage', name: 'processing-shop-manage', component: () => import('@/views/ProcessingShopManage.vue'), meta: { title: '加工坊协作' } },
  { path: 'passports', name: 'passports', component: () => import('@/views/PassportListView.vue'), meta: { title: '批次护照' } },
      { path: 'dispatch-board', name: 'dispatch-board', component: () => import('@/views/DispatchBoardView.vue'), meta: { title: '调度看板' } },
      { path: 'dispatch-list', name: 'dispatch-list', component: () => import('@/views/DispatchListView.vue'), meta: { title: '派单列表' } },
      { path: 'dispatch-audit', name: 'dispatch-audit', component: () => import('@/views/DispatchAuditView.vue'), meta: { title: '改派审计' } },
      { path: 'satisfaction', name: 'satisfaction', component: () => import('@/views/SatisfactionView.vue'), meta: { title: '满意度调研' } },
      { path: 'appeals', name: 'appeals', component: () => import('@/views/AppealReviewView.vue'), meta: { title: '申诉工单' } },
    ],
  },
  { path: '/:pathMatch(.*)*', redirect: '/dashboard' },
]

const router = createRouter({
  history: createWebHistory(),
  routes,
})

// 全局守卫：未登录跳登录；已登录访问 /login 跳看板
router.beforeEach((to) => {
  const auth = useAuthStore()
  if (!auth.initialized) auth.init()

  const loggedIn = auth.isLoggedIn
  if (!to.meta.public && !loggedIn) {
    return { name: 'login', query: { redirect: to.fullPath } }
  }
  if (to.name === 'login' && loggedIn) {
    return { name: 'dashboard' }
  }
  return true
})

export default router
