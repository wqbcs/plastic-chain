/**
 * useHomeLogic - 首页纯业务逻辑 composable
 *
 * 提取自 Home.vue，便于独立测试。
 * 核心职责：
 *   - 功能入口卡片配置
 *   - 用户问候语
 *   - 通知角标文本（最多 99+）
 */
import { computed } from 'vue'
import { translate } from '@/locale/i18n'

/**
 * getCards：首页功能入口卡片配置（R17 新增 DPPScan 入口）
 * 文案按当前语言惰性求值。
 */
export function getCards() {
  const defs = [
    { name: 'ai', titleKey: 'home.card_ai_title', descKey: 'home.card_ai_desc', icon: 'photo-o', path: '/ai' },
    { name: 'points', titleKey: 'home.card_mall_title', descKey: 'home.card_mall_desc', icon: 'gift-o', path: '/mall' },
    { name: 'trace', titleKey: 'home.card_trace_title', descKey: 'home.card_trace_desc', icon: 'scan', path: '/trace' },
    { name: 'dpp', titleKey: 'home.card_dpp_title', descKey: 'home.card_dpp_desc', icon: 'certificate', path: '/dpp-scan' },
  ]
  return defs.map((d) => ({
    ...d,
    get title() {
      return translate(d.titleKey)
    },
    get desc() {
      return translate(d.descKey)
    },
  }))
}

/**
 * getGreeting：用户问候语（已登录显示昵称，未登录显示欢迎语）
 */
export function getGreeting(nickname) {
  return nickname ? translate('home.greeting', { name: nickname }) : translate('home.welcome')
}

/**
 * getBadgeText：通知红点角标（最多 99+）
 */
export function getBadgeText(unreadCount) {
  const n = unreadCount || 0
  return n > 99 ? '99+' : String(n)
}

/**
 * calculatePointsBalance：积分余额计算
 */
export function calculatePointsBalance(earned, spent) {
  return (earned || 0) - (spent || 0)
}

/**
 * calculateCarbonTons：碳减排单位换算（kg → tons）
 */
export function calculateCarbonTons(kg) {
  return Number(kg || 0) / 1000
}
