// 后台订单状态的唯一口径来源。
//
// 为什么单独立一个文件：同一套枚举原来在三个页面各写一份，而且全都只覆盖了一半——
// 运营看板/兑换订单页把回收订单的状态表写成 { PENDING, COMPLETED }，
// 而后端 recycling_orders 实际只产出 PENDING_VERIFY / VERIFIED / REJECTED / EXPIRED，
// 结果是「近期订单」里每行都直接显示 VERIFIED 这种原始大写码，还挂着灰色 tag。
// 用户看到的是一串他看不懂的英文，而且没人会去改——它看起来像「技术字段」。
//
// 两类订单的状态机不同（回收订单讲核验，兑换订单讲自提），所以不能强行合并成一张表；
// 但每类只有一份，视图只负责调 label / tag，不再自己定义。

export type TagKind = 'success' | 'warning' | 'danger' | 'info' | ''

/** 回收订单：recycling_orders.status，流转由「提交 → 核验员核销 → 超时关闭 / 驳回」产生。 */
export const RECYCLING_STATUS_LABELS: Record<string, string> = {
  PENDING_VERIFY: '待核验',
  VERIFIED: '已通过',
  REJECTED: '已驳回',
  // 与 C 端同一档口径：后台叫「已关闭」，括号里点明是超时未核销，
  // 避免运营把它读成「被人工关闭」。
  EXPIRED: '已关闭（超时）',
}

/** 兑换订单：exchange_orders.status，PENDING 是「已下单、等用户到点自提」。 */
export const EXCHANGE_STATUS_LABELS: Record<string, string> = {
  PENDING: '待自提',
  COMPLETED: '已完成',
  CANCELLED: '已取消',
}

const RECYCLING_STATUS_TAGS: Record<string, TagKind> = {
  PENDING_VERIFY: 'warning',
  VERIFIED: 'success',
  REJECTED: 'danger',
  EXPIRED: 'info',
}

const EXCHANGE_STATUS_TAGS: Record<string, TagKind> = {
  PENDING: 'warning',
  COMPLETED: 'success',
  CANCELLED: 'info',
}

/**
 * 未知状态回退成原始码，而不是「未知」：原始码虽然不好看，但能让运营截图给开发定位，
 * 静默成「未知」会把「后端加了新状态」这件事彻底藏起来。
 */
function labelOf(table: Record<string, string>, status?: string | null): string {
  if (!status) return '—'
  return table[status] || status
}

function tagOf(table: Record<string, TagKind>, status?: string | null): TagKind {
  if (!status) return 'info'
  return table[status] || 'info'
}

export function recyclingStatusLabel(status?: string | null): string {
  return labelOf(RECYCLING_STATUS_LABELS, status)
}

export function recyclingStatusTag(status?: string | null): TagKind {
  return tagOf(RECYCLING_STATUS_TAGS, status)
}

export function exchangeStatusLabel(status?: string | null): string {
  return labelOf(EXCHANGE_STATUS_LABELS, status)
}

export function exchangeStatusTag(status?: string | null): TagKind {
  return tagOf(EXCHANGE_STATUS_TAGS, status)
}

/** 回收订单的状态筛选页签顺序（后台核验审核页用）。 */
export const RECYCLING_STATUS_TABS = [
  { value: 'PENDING_VERIFY', label: '待核验' },
  { value: 'VERIFIED', label: '已通过' },
  { value: 'REJECTED', label: '已驳回' },
  { value: 'EXPIRED', label: '已关闭' },
]
