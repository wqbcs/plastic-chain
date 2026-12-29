/**
 * 减碳里程碑 · 展示层派生。
 *
 * 唯一事实来源是 GET /gamification/center 的 milestones（服务端按
 * gamification.milestone.carbon_kg 配置下发，默认 50/100/500/1000）。
 * 此前 UserProfile.vue 自己写死了 10/50/100/500/1000 五档，多出一个
 * 后端根本不存在的「10 kg」档 —— 页面在替服务端撒谎。这里只做呈现派生：
 * 进度比例、哪一档是「下一档」、还差多少。
 */

/** 与 locale 对齐的档位文案键；未收录的档位由调用方回退成「N kg」。 */
const MILESTONE_LABEL_KEYS = {
  10: 'profile.milestone_10',
  50: 'profile.milestone_50',
  100: 'profile.milestone_100',
  500: 'profile.milestone_500',
  1000: 'profile.milestone_1000',
}

/** 返回档位对应的 i18n 键；服务端新增未收录档位时返回 null。 */
export function milestoneLabelKey(carbonKg) {
  const kg = Number(carbonKg)
  if (!Number.isFinite(kg) || kg <= 0) return null
  return MILESTONE_LABEL_KEYS[kg] || null
}

/**
 * 把服务端里程碑整理成可渲染列表。
 * - progress：0~1，已达成为 1（当前值按阈值封顶，不会出现 12/10）
 * - isNext：第一个未达成的那一档，页面据此高亮
 * - gapKg：距该档还差多少 kg（仅未达成时有意义）
 */
export function decorateMilestones(list, carbonKg) {
  const current = Number(carbonKg) > 0 ? Number(carbonKg) : 0
  const source = Array.isArray(list) ? list : []
  const sorted = source
    .map((m) => ({
      carbonKg: Number(m && m.carbon_kg),
      label: m && m.label,
      reached: Boolean(m && m.reached),
    }))
    .filter((m) => Number.isFinite(m.carbonKg) && m.carbonKg > 0)
    .sort((a, b) => a.carbonKg - b.carbonKg)

  let nextMarked = false
  return sorted.map((m) => {
    const reached = current >= m.carbonKg
    const isNext = !reached && !nextMarked
    if (isNext) nextMarked = true
    const progress = reached ? 1 : Math.min(1, Math.max(0, current / m.carbonKg))
    return {
      carbonKg: m.carbonKg,
      label: m.label,
      labelKey: milestoneLabelKey(m.carbonKg),
      reached,
      isNext,
      progress,
      // 模板直接拿去当 style 宽度；保留原始比例给单测断言用。
      progressPercent: Math.round(progress * 1000) / 10,
      gapKg: reached ? 0 : Math.round((m.carbonKg - current) * 10) / 10,
    }
  })
}

/** 列表里第一个未达成的档位；全部达成返回 null。 */
export function nextMilestone(list, carbonKg) {
  const decorated = decorateMilestones(list, carbonKg)
  for (const item of decorated) {
    if (item.isNext) return item
  }
  return null
}

/**
 * 「还差多少」文案参数：差 2.3 kg → { gap: '2.3' }。
 * 不换算成「还投几趟」——一趟的重量是估算值，页面越少第二套口径越好。
 */
export function milestoneGapText(item) {
  if (!item || !item.isNext || item.gapKg <= 0) return null
  return { gap: item.gapKg.toFixed(1) }
}
