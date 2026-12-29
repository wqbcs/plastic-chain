/**
 * 「我的」抽屉里的二级入口。
 *
 * 这些页面早已实现并通过门禁，但此前没有任何入口——用户只能靠外部链接
 * 或手输地址到达（典型"做完了没接通"）。统一在这里声明后，Home.test.js
 * 会机械校验每条入口都能命中真实路由。
 *
 * 不包含 /notification-settings：它已由通知中心内的按钮进入，避免重复入口。
 * 文案按当前语言惰性求值，避免配置里写死中文。
 *
 * 2026-12-27 补 /verifier：核验员工作台自己带手机号+密码登录，页面完整可用，
 * 但它是整条核验链路（/verify-scan、/verify-stock、/verify-report）的唯一入口，
 * 而它本身没有任何入口 —— 核验链路在 C 端是完全不可达的死链。核验/存证是
 * 项目的信任层展示面，演示时打不开等于不存在，所以放进抽屉最底部。
 */
import { translate } from '@/locale/i18n'

const MENU_DEFS = [
  { name: 'profile', titleKey: 'home.menu_profile', path: '/profile' },
  { name: 'tasks', titleKey: 'home.menu_tasks', path: '/tasks' },
  { name: 'points-ledger', titleKey: 'home.menu_points_ledger', path: '/points-ledger' },
  // 投递记录排在积分流水之前：用户关心的是「我那袋货核验了没有」，
  // 积分的来龙去脉是第二层。此前投递后到核验之间没有任何界面可见。
  { name: 'my-deliveries', titleKey: 'home.menu_deliveries', path: '/my-deliveries' },
  // FE-10 争议申诉：驳回订单的复核工单与裁决结论，紧接投递记录便于回看。
  { name: 'appeals', titleKey: 'home.menu_appeals', path: '/appeals' },
  { name: 'certificate', titleKey: 'home.menu_certificate', path: '/certificates' },
  { name: 'share', titleKey: 'home.menu_share', path: '/share' },
  { name: 'gamification', titleKey: 'home.menu_gamification', path: '/gamification' },
  { name: 'leaderboard', titleKey: 'home.menu_leaderboard', path: '/leaderboard' },
  { name: 'challenges', titleKey: 'home.menu_challenges', path: '/challenges' },
  { name: 'league', titleKey: 'home.menu_league', path: '/league' },
  { name: 'dpp', titleKey: 'home.menu_dpp', path: '/dpp-scan' },
  { name: 'verifier', titleKey: 'home.menu_verifier', path: '/verifier' },
]

export const HOME_MENU = MENU_DEFS.map((d) => ({
  name: d.name,
  titleKey: d.titleKey,
  path: d.path,
  get title() {
    return translate(d.titleKey)
  },
}))
