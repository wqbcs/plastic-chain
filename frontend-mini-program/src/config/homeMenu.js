/**
 * 「我的」抽屉里的二级入口。
 *
 * 这些页面早已实现并通过门禁，但此前没有任何入口——用户只能靠外部链接
 * 或手输地址到达（典型"做完了没接通"）。统一在这里声明后，Home.test.js
 * 会机械校验每条入口都能命中真实路由。
 *
 * 不包含 /notification-settings：它已由通知中心内的按钮进入，避免重复入口。
 */
export const HOME_MENU = [
  { name: 'profile', title: '我的主页', path: '/profile' },
  { name: 'tasks', title: '任务中心', path: '/tasks' },
  { name: 'points-ledger', title: '积分流水', path: '/points-ledger' },
  { name: 'certificate', title: '我的环保证书', path: '/certificates' },
  { name: 'share', title: '邀请好友', path: '/share' },
  { name: 'gamification', title: '成长中心', path: '/gamification' },
  { name: 'leaderboard', title: '排行榜', path: '/leaderboard' },
  { name: 'challenges', title: '环保挑战', path: '/challenges' },
  { name: 'league', title: '跨校联赛', path: '/league' },
  { name: 'dpp', title: '数字产品护照', path: '/dpp-scan' },
]
