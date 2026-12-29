/**
 * 挑战的时间维度：剩余天数 + 截止状态。
 *
 * 背景：后端 `challenges` 表一直有 `start_at` / `end_at`，接口也整体下发，
 * 但页面从来没渲染过——于是「积分冲刺挑战」这个名字承诺了紧迫感，屏上却
 * 给不出「还剩几天」。挑战的本质是有限期承诺，没有期限的挑战等于一条公告。
 *
 * 这里只做纯计算，不读时钟、不碰 DOM：now 由调用方传入，便于单测。
 * 天数取「向上取整」——剩下 1 小时也算「还剩 1 天」，说「还剩 0 天」等于
 * 让学生以为已经结束。
 */

const DAY_MS = 24 * 60 * 60 * 1000

/** 剩余天数（向上取整，已结束返回 0）。endAt 非法时返回 null，由调用方决定不显示。 */
export function daysLeft(endAt, now = new Date()) {
  const end = parseTime(endAt)
  const base = parseTime(now)
  if (!end || !base) return null
  const diff = end.getTime() - base.getTime()
  if (diff <= 0) return 0
  return Math.ceil(diff / DAY_MS)
}

/** 截止状态：'ended' | 'today' | 'soon'（≤3 天）| 'active'。 */
export function deadlineState(endAt, now = new Date()) {
  const days = daysLeft(endAt, now)
  if (days === null) return 'unknown'
  if (days <= 0) return 'ended'
  if (days === 1) return 'today'
  if (days <= SOON_DAYS) return 'soon'
  return 'active'
}

/** 「快到期」阈值：3 天。挑战以周为单位，3 天内是「这周再不去就来不及」。 */
export const SOON_DAYS = 3

/** 把 start_at / end_at 解析成 Date；兼容后端 time.Time 的 RFC3339 字符串与毫秒数。 */
export function parseTime(value) {
  if (value instanceof Date) return Number.isNaN(value.getTime()) ? null : value
  if (typeof value === 'number') {
    const d = new Date(value)
    return Number.isNaN(d.getTime()) ? null : d
  }
  if (typeof value === 'string' && value) {
    const d = new Date(value)
    return Number.isNaN(d.getTime()) ? null : d
  }
  return null
}

/**
 * 「还差多少」必须按屏上显示精度算。
 *
 * 背景：进度行印的是四舍五入到 1 位小数的当前值（7.65 → 7.7），若差额另用
 * 原始值 50 - 7.65 = 42.35 → 42.4，同屏出现 7.7 + 42.4 = 50.1 ≠ 50，学生
 * 拿手指一算就发现对不上。差额 = 目标 - 屏上那个数，而不是目标 - 真实值。
 *
 * @param {number} current 原始当前值
 * @param {number} target  目标值
 * @param {(v:number,d?:number)=>string} trim 与进度行同一个格式化函数
 */
export function gapToTarget(current, target, trim) {
  const tgt = Number(target) || 0
  if (tgt <= 0) return 0
  const cur = Math.max(0, Math.min(Number(current) || 0, tgt))
  const shown = Number(trim ? trim(cur, 1) : cur)
  const gap = tgt - (Number.isFinite(shown) ? shown : cur)
  return gap > 0 ? Number(trim ? trim(gap, 1) : gap) : 0
}

/** 截止日期的「月/日」，供 i18n 模板填 {month} {day}。 */
export function monthDay(endAt) {
  const end = parseTime(endAt)
  if (!end) return null
  return { month: end.getMonth() + 1, day: end.getDate() }
}
