/**
 * 徽章图标映射 · 两页共用。
 *
 * 「我的资料」与「游戏化中心」各画一套徽章墙，此前两张页面对同一个 key
 * 给出不同图标（资料页一枚蓝勾、中心页统一一枚金色勋章），同一枚徽章在
 * 两处长得不一样。图标只跟 key 走，放在这里当唯一来源。
 *
 * 只映射图标，不映射颜色：解锁/锁定的视觉由各自页面的样式决定，
 * 避免又把蓝/绿/金三分色带回来。
 */
const BADGE_ICONS = {
  first_recycle: 'success',
  heavy_recycler: 'medal-o',
  top_ten: 'star-o',
  inviter: 'friends-o',
  streak_recycler: 'fire-o',
}

/** 未知 key 退回中性勋章，绝不返回 undefined（否则模板会渲染成空白）。 */
export function badgeIcon(key) {
  return BADGE_ICONS[key] || 'medal-o'
}
