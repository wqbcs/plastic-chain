/**
 * 积分流水的展示口径。
 *
 * 为什么要有这个文件：PointsLedger.vue 原来自己维护了一套来源码表
 * （RECYCLE / VERIFY / EXCHANGE / ADMIN / INVITE / CHALLENGE），
 * 与后端真实写入的 source_type 完全不相交 ——
 * 后端是 RECYCLE_VERIFY / DAILY_BONUS / WECHAT_LOGIN_BONUS / TASK_REWARD /
 * PLANET_UNLOCK / INVITE_REWARD / REGISTRATION_BONUS / EXCHANGE / ADMIN_ADJUST
 * （见 backend/internal/domain/points/sources.go）。
 * 结果是每一行流水都把英文原始码甩到屏幕上，图标也全走默认值。
 *
 * 来源清单的真身在后端 sources.go，这里只补「码 → 该给用户看的词」，
 * 词条复用 points_ledger.filter_*（筛选器与列表因此说的是同一句话）。
 */

/** source_type → i18n 键。与后端 domain/points.Sources() 一一对应。 */
export const SOURCE_LABEL_KEYS = {
  REGISTRATION_BONUS: 'points_ledger.filter_registration_bonus',
  WECHAT_LOGIN_BONUS: 'points_ledger.filter_wechat_login_bonus',
  RECYCLE_VERIFY: 'points_ledger.filter_recycle_verify',
  DAILY_BONUS: 'points_ledger.filter_daily_bonus',
  TASK_REWARD: 'points_ledger.filter_task_reward',
  PLANET_UNLOCK: 'points_ledger.filter_planet_unlock',
  INVITE_REWARD: 'points_ledger.filter_invite_reward',
  CHALLENGE_REWARD: 'points_ledger.filter_challenge_reward',
  EXCHANGE: 'points_ledger.filter_exchange',
  ADMIN_ADJUST: 'points_ledger.filter_admin_adjust',
}

/** source_type → vant 图标名（没登记的走 balance-o，不静默成空白格）。 */
export const SOURCE_ICONS = {
  REGISTRATION_BONUS: 'coupon-o',
  WECHAT_LOGIN_BONUS: 'wechat',
  // Vant 没有 recycle 图标，用 exchange（循环箭头）表意，避免空占位
  RECYCLE_VERIFY: 'exchange',
  DAILY_BONUS: 'fire-o',
  TASK_REWARD: 'medal-o',
  PLANET_UNLOCK: 'star-o',
  INVITE_REWARD: 'friends-o',
  // 挑战奖励：奖杯比奖牌更贴「完成一项挑战」
  CHALLENGE_REWARD: 'award-o',
  EXCHANGE: 'gift-o',
  ADMIN_ADJUST: 'setting-o',
}

/**
 * 只在「这笔没留在你账上」或「钱退回来了」时才标状态。
 * AWAITING / CREDITED 不标：余额已经把金额算进去了，
 * 再挂一个「待入账」的章，用户会以为余额是假的。
 */
export const STATUS_LABEL_KEYS = {
  VOIDED: 'points_ledger.status_voided',
  RETURNED: 'points_ledger.status_returned',
}

/**
 * 来源类型展示名；没有词条就回落原始码，不臆造译名。
 *
 * EXCHANGE 一个码承载两种相反的事：花积分换东西（amount < 0）和取消兑换退回
 * （amount > 0）。原先两种情况都是「兑换支出」，于是退款那一行写着「兑换支出
 * +50」——支出却加了分，用户会以为账记错了。这里按金额方向分开口径。
 *
 * @param {string} sourceType 后端 source_type
 * @param {(k: string) => string} t 翻译函数
 * @param {number} [amount] 该笔积分变动额（正=入账，负=出账）
 */
export function sourceTypeLabel(sourceType, t, amount) {
  if (!sourceType) return ''
  if (sourceType === 'EXCHANGE' && Number(amount) > 0) {
    const refund = t('points_ledger.exchange_refund')
    if (refund !== 'points_ledger.exchange_refund') return refund
  }
  const key = SOURCE_LABEL_KEYS[sourceType]
  if (!key) return String(sourceType)
  const label = t(key)
  return label === key ? String(sourceType) : label
}

/** 图标名；未知来源给通用图标，不留空格子。 */
export function sourceTypeIcon(sourceType) {
  return SOURCE_ICONS[sourceType] || 'balance-o'
}

/** 需要提示的状态徽标文案；正常状态返回空串（不渲染）。 */
export function statusBadge(status, t) {
  const key = STATUS_LABEL_KEYS[status]
  if (!key) return ''
  const label = t(key)
  return label === key ? String(status) : label
}

/**
 * 流水行的副标题（detail 行）。
 *
 * 规则：后端写的 description 是「可复算的事实」（重量 / 材质 / 单价 / 品类），
 * 这里只做两件收尾——去掉与主标题同一句的冗余、去掉与主标题重复的前缀。
 *
 * 为什么要有第二步：核验流水的 description 是「回收核验 0.50 kg PET · 10 分/kg + 碳积分」，
 * 而主标题已经是「回收核验」，整句照搬会出现「回收核验 / 回收核验 0.50 kg…」的复读。
 * 剥前缀只剥「主标题 + 空格」这一种确定形态，不做模糊匹配——description 里
 * 自带的其他内容一个字都不许动。
 *
 * @param {string} sourceType 后端 source_type
 * @param {string} description 后端写的 description
 * @param {string} label 主标题（sourceTypeLabel 的结果）
 * @returns {string} 要显示的副标题；无内容返回空串（模板不渲染这一行）
 */
export function ledgerDetail(sourceType, description, label) {
  const desc = (description || '').trim()
  if (!desc) return ''
  if (desc === label) return ''
  const head = label ? `${label} ` : ''
  if (head && desc.startsWith(head)) return desc.slice(head.length).trim()
  return desc
}
