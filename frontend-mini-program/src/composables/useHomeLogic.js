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

/**
 * getCards：首页功能入口卡片配置（R17 新增 DPPScan 入口）
 */
export function getCards() {
  return [
    { name: 'ai', title: 'AI 回收', desc: '拍照识别材质', icon: 'photograph-o', path: '/ai' },
    { name: 'points', title: '积分商城', desc: '用积分兑换好物', icon: 'gift-o', path: '/mall' },
    { name: 'trace', title: '溯源查询', desc: '扫码查循环履历', icon: 'scan', path: '/trace' },
    { name: 'dpp', title: '数字护照', desc: '扫码验真·查材料', icon: 'certificate', path: '/dpp-scan' },
  ]
}

/**
 * getGreeting：用户问候语（已登录显示昵称，未登录显示欢迎语）
 */
export function getGreeting(nickname) {
  return nickname ? `你好，${nickname}` : '欢迎使用塑链'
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
