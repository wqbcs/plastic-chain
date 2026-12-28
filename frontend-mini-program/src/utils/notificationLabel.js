/**
 * notificationLabel.js - 通知事件类型 → 展示文案键 / 标签配色的唯一映射。
 *
 * 为什么单独抽出来：后端 event_type 是给机器看的码（verify_pass /
 * RECYCLING_ORDER_EXPIRED…），直接上屏就是一行大写英文，用户读不懂。
 * 早前页面用 `EVENT_LABELS[type] || type` 回落，于是历史事件码
 * RECYCLING_ORDER_EXPIRED 原样出现在了通知列表里（实拍抓到）。
 *
 * 未登记的码一律回落到「通知」——宁可少说一个字，也不把内部码丢给用户。
 */

/**
 * 与后端 NotificationEventCatalog 对齐的真实事件。
 *
 * issue_reported 不在订阅目录里（它由 Broadcast 发给管理员，不是用户可订阅项），
 * 但管理员从 C 端打开通知中心时同样会读到这批记录，所以也要有文案。
 */
export const EVENT_LABEL_KEYS = {
  verify_pass: 'notify.event_verify_pass',
  streak_unlock: 'notify.event_streak_unlock',
  planet_unlock: 'notify.event_planet_unlock',
  recycling_order_expired: 'notify.event_recycling_order_expired',
  issue_reported: 'notify.event_issue_reported',
}

/** 未知类型（含空值）用的兜底文案键。 */
export const NOTIFY_GENERIC_KEY = 'notify.generic'

/**
 * 历史事件码用的是全大写（RECYCLING_ORDER_EXPIRED），库里还有存量记录，
 * 只按原样查表会让那 20 条退化成笼统的「通知」。归一后再查。
 */
function normalizeType(type) {
  return typeof type === 'string' ? type.trim().toLowerCase() : ''
}

/**
 * 事件类型的展示文案键。
 * @param {unknown} type 后端下发的 event_type
 * @returns {string} i18n 词条键
 */
export function eventLabelKey(type) {
  const key = normalizeType(type)
  if (!key) return NOTIFY_GENERIC_KEY
  return EVENT_LABEL_KEYS[key] || NOTIFY_GENERIC_KEY
}

/**
 * 事件标签的 vant Tag 配色。
 * @param {unknown} type 后端下发的 event_type
 * @returns {'success'|'warning'|'primary'}
 */
export function eventTagType(type) {
  const key = normalizeType(type)
  if (key === 'verify_pass') return 'success'
  if (key === 'streak_unlock' || key === 'recycling_order_expired') return 'warning'
  return 'primary'
}
