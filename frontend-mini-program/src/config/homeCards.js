/**
 * 首页功能入口的单一事实来源。
 *
 * 抽成配置而不是写死在 Home.vue 里，是为了让「入口 → 路由」的关系可被测试
 * 机械校验：曾出现 /map-nearby 页面完整实现、路由也已注册，但首页没有任何
 * 入口，用户永远到不了（属于"做了但没接通"）。
 *
 * 约束：这里只描述入口本身，不承载业务逻辑；路由是否存在由路由表决定。
 * 文案按当前语言惰性求值（translate 读取本机语言缓存），新增入口只需补
 * i18n 词条，不在本文件写死中文。
 */
import { translate } from '@/locale/i18n'

const CARD_DEFS = [
  { name: 'ai', titleKey: 'home.card_ai_title', descKey: 'home.card_ai_desc', icon: 'photo-o', path: '/ai', tone: 'primary' },
  { name: 'mall', titleKey: 'home.card_mall_title', descKey: 'home.card_mall_desc', icon: 'gift-o', path: '/mall', tone: 'accent' },
  { name: 'trace', titleKey: 'home.card_trace_title', descKey: 'home.card_trace_desc', icon: 'scan', path: '/trace', tone: 'primary' },
  { name: 'map', titleKey: 'home.card_map_title', descKey: 'home.card_map_desc', icon: 'location-o', path: '/map-nearby', tone: 'primary' },
  { name: 'impact', titleKey: 'home.card_impact_title', descKey: 'home.card_impact_desc', icon: 'chart-trending-o', path: '/my-impact', tone: 'neutral' },
  { name: 'planet', titleKey: 'home.card_planet_title', descKey: 'home.card_planet_desc', icon: 'like-o', path: '/planets', tone: 'primary' },
]

export const HOME_CARDS = CARD_DEFS.map((d) => ({
  name: d.name,
  titleKey: d.titleKey,
  descKey: d.descKey,
  icon: d.icon,
  tone: d.tone,
  path: d.path,
  get title() {
    return translate(d.titleKey)
  },
  get desc() {
    return translate(d.descKey)
  },
}))
