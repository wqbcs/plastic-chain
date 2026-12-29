// 运营看板 KPI 卡的取值与格式化。
// 抽成纯函数而不是留在 SFC 的 computed 里，是因为「后端原始浮点直接上屏」这个坑
// 反复出现过（carbon 曾显示 90.188，而同一屏的公斤数显示 41.7，一个三位小数一个一位）。
// 卡片长什么样是一次产品决定，得能被单测钉住。

import { fmtInt, fmtKg } from './format'

export interface StatCard {
  /** 稳定标识：视图按它隐藏/排序，不按中文 label 做字符串匹配。 */
  key: string
  label: string
  value: string
}

export interface DashboardSummaryLike {
  user_total?: number | null
  item_total?: number | null
  recovery_total?: number | null
  order_total?: number | null
  total_recycled_kg?: number | null
  total_carbon_kg?: number | null
  pending_orders?: number | null
  today_orders?: number | null
  recent_orders?: unknown[] | null
}

/**
 * 概览接口失败时整排数字都是接口失败后的占位 0，不是真实值。
 * 此时一律显示「—」，与北极星卡的失败态保持一致——同一屏里
 * 一处写「—」一处写 0，运营只会记住那个 0。
 *
 * `omitKeys` 给「某项已经在别处占了一整块」用：待处理单数一旦升成首屏行动条，
 * 网格里再留一格就是同一个数字说两遍，而且会让行动项和规模量混成同一类。
 */
export function buildStatCards(
  summary: DashboardSummaryLike | null | undefined,
  failed: boolean,
  omitKeys: string[] = [],
): StatCard[] {
  const s = summary || {}
  const value = (text: string): string => (failed ? '—' : text)
  const all: StatCard[] = [
    { key: 'users', label: '注册用户', value: value(fmtInt(s.user_total)) },
    { key: 'items', label: '兑换商品', value: value(fmtInt(s.item_total)) },
    // recovery_total 装的是 active_points = 活跃回收点数，原来标成「活跃积分」是错的：
    // 运营会拿这个数当积分池规模，跟 points_circulated 对不上就对不出账。
    { key: 'points', label: '活跃回收点', value: value(fmtInt(s.recovery_total)) },
    { key: 'orders', label: '兑换订单', value: value(fmtInt(s.order_total)) },
    { key: 'recycled', label: '总回收量(kg)', value: value(fmtKg(s.total_recycled_kg)) },
    { key: 'carbon', label: '碳减排(kg)', value: value(fmtKg(s.total_carbon_kg)) },
    { key: 'pending', label: '待核验回收单', value: value(fmtInt(s.pending_orders)) },
    // 原来是「近期订单」，取 recent_orders.length —— 那只是个固定 5 条列表的长度，
    // 恒等于 5，下方表格里就摆着这五条，纯重复。换成「今日提交」：它是唯一能回答
    // 「今天平台有没有在动」的数，而且后端早就在返回 today_orders，只是一直没上屏。
    { key: 'today', label: '今日提交', value: value(fmtInt(s.today_orders)) },
  ]
  if (omitKeys.length === 0) return all
  return all.filter((c) => !omitKeys.includes(c.key))
}
