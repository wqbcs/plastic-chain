/**
 * 徽章判定规则（纯函数，便于单测）。
 *
 * 关键口径：recycle_10 / recycle_100 按「核验通过的回收次数」判定，
 * 不是累计重量。重量是环保量，次数才是行为频次；用 kg 判次数会让
 * 一个 10kg 的大件顶替 10 次回收，徽章语义失真。
 *
 * @param {Array<{key: string}>} badges 徽章定义列表
 * @param {{recycledCount?: number, carbonKg?: number, certificates?: number}} stats
 *   recycledCount 来自 /users/me 的 user.total_recycled_count（服务端核验时原子累加）
 * @returns {Array} 带 earned 标记的新数组（不修改入参）
 */
export function evaluateBadges(badges, stats = {}) {
  const count = Number(stats.recycledCount) || 0
  const carbon = Number(stats.carbonKg) || 0
  const certs = Number(stats.certificates) || 0

  return (badges || []).map((b) => {
    let earned = false
    switch (b.key) {
      case 'first_recycle':
        earned = count >= 1
        break
      case 'recycle_10':
        earned = count >= 10
        break
      case 'recycle_100':
        earned = count >= 100
        break
      case 'carbon_10kg':
        earned = carbon >= 10
        break
      case 'carbon_100kg':
        earned = carbon >= 100
        break
      case 'cert_1':
        earned = certs >= 1
        break
      default:
        earned = false
    }
    return { ...b, earned }
  })
}

/**
 * 徽章段位阈值（累计减碳 kg 口径）。
 *
 * 与后端 `internal/service/gamification_service.go` 的 `badgeLevelOf()`
 * 必须逐档同源：BRONZE <20、SILVER ≥20、GOLD ≥50、DIAMOND ≥100。
 * 改一端就要改另一端，`badgeRules.test.js` 锁了四档边界值。
 * 这里只用于「离下一级还差多少」的提示，不参与段位判定本身（判定仍以后端为准）。
 */
export const TIER_THRESHOLDS = [
  { code: 'BRONZE', minKg: 0 },
  { code: 'SILVER', minKg: 20 },
  { code: 'GOLD', minKg: 50 },
  { code: 'DIAMOND', minKg: 100 },
]

/**
 * 离下一段位还差多少 kg。
 *
 * 徽章按「累计减碳 kg」判定（不是次数），所以这里报的也是 kg，
 * 不能翻译成「再投几次」——那会和商城页的趟数口径混淆。
 *
 * @param {number} carbonKg 累计减碳 kg
 * @param {string} [level] 当前段位码（后端给的原值，优先用它定位）
 * @returns {{nextCode: string, gapKg: number}|null} 已满级返回 null
 */
export function nextTierGap(carbonKg, level) {
  const kg = Number(carbonKg) || 0
  const cur = (level || '').toUpperCase()
  // 优先按后端段位定位下一档；段位缺失时才退回按 kg 推。
  let idx = TIER_THRESHOLDS.findIndex((t) => t.code === cur)
  if (idx < 0) {
    idx = 0
    for (let i = TIER_THRESHOLDS.length - 1; i >= 0; i -= 1) {
      if (kg >= TIER_THRESHOLDS[i].minKg) {
        idx = i
        break
      }
    }
  }
  const next = TIER_THRESHOLDS[idx + 1]
  if (!next) return null
  const gap = Math.round((next.minKg - kg) * 100) / 100
  // 段位已到顶但 kg 还没到的极端情形（数据延迟）：给 0 而不是负数。
  return { nextCode: next.code, gapKg: gap > 0 ? gap : 0 }
}

/** 徽章等级段位码 → i18n 键（复用 trace 段位译名，四语言一致）。 */
const TIER_I18N_KEY = {
  BRONZE: 'trace.badge_bronze',
  SILVER: 'trace.badge_silver',
  GOLD: 'trace.badge_gold',
  DIAMOND: 'trace.badge_diamond',
}

/**
 * 返回段位码对应的 i18n 键；未知段位码返回 null，由调用方回退原值。
 * @param {string} code 后端 badge_level 原值（BRONZE/SILVER/GOLD…）
 * @returns {string|null}
 */
export function tierLabelKey(code) {
  return TIER_I18N_KEY[(code || '').toUpperCase()] || null
}
