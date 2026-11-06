/**
 * 首页功能入口的单一事实来源。
 *
 * 抽成配置而不是写死在 Home.vue 里，是为了让「入口 → 路由」的关系可被测试
 * 机械校验：曾出现 /map-nearby 页面完整实现、路由也已注册，但首页没有任何
 * 入口，用户永远到不了（属于"做了但没接通"）。
 *
 * 约束：这里只描述入口本身，不承载业务逻辑；路由是否存在由路由表决定。
 */
export const HOME_CARDS = [
  { name: 'ai', title: 'AI 回收', desc: '拍照识别材质', icon: 'photograph-o', path: '/ai' },
  { name: 'mall', title: '积分商城', desc: '用积分兑换好物', icon: 'gift-o', path: '/mall' },
  { name: 'trace', title: '溯源查询', desc: '扫码查循环履历', icon: 'scan', path: '/trace' },
  { name: 'map', title: '附近回收点', desc: '查找最近投放点', icon: 'location-o', path: '/map-nearby' },
  { name: 'impact', title: '我的影响', desc: '个人碳足迹与分享', icon: 'chart-line', path: '/my-impact' },
  { name: 'planet', title: '星球解锁', desc: '按减碳解锁星球', icon: 'like-o', path: '/gamification' },
]
