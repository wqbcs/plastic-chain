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

/** 徽章等级段位码 → i18n 键（复用 trace 段位译名，四语言一致）。 */
const TIER_I18N_KEY = {
  BRONZE: 'trace.badge_bronze',
  SILVER: 'trace.badge_silver',
  GOLD: 'trace.badge_gold',
}

/**
 * 返回段位码对应的 i18n 键；未知段位码返回 null，由调用方回退原值。
 * @param {string} code 后端 badge_level 原值（BRONZE/SILVER/GOLD…）
 * @returns {string|null}
 */
export function tierLabelKey(code) {
  return TIER_I18N_KEY[(code || '').toUpperCase()] || null
}
