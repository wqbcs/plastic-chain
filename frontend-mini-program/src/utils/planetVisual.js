/**
 * 星球视觉映射：把「8 颗一模一样的灰星」变成一眼能认的 8 颗球。
 *
 * 三条规则，全部由数据推导，页面里不写死任何一颗星球的外观：
 *  1. 颜色跟 code 走。水星灰、金星金、地球蓝、火星红、木星橙、土星淡金、
 *     天王星青、海王星深蓝——顺序与「离太阳远近」同向，学生不必记名字也能对上。
 *  2. 直径跟 unlock_carbon_kg 走，按对数压缩。阈值从 10 kg 到 2000 kg 跨 200 倍，
 *     线性映射会让水星小到看不见、海王星撑破格子，所以用 log 归一。
 *  3. 状态三态：已解锁（实心带勾）/ 下一颗（描边外环）/ 未解锁（压暗半透明）。
 *
 * 只导出纯函数，不碰 DOM，便于单测。
 */

/** code → 球体配色（高中低三个色阶，够画一个球）。 */
const PLANET_PALETTE = {
  MERCURY: { core: '#d8dde6', edge: '#8b929e' },
  VENUS: { core: '#f5c85c', edge: '#b07f1e' },
  EARTH: { core: '#4fb8ee', edge: '#0f5f96' },
  MARS: { core: '#ea6b3f', edge: '#8f2c12' },
  JUPITER: { core: '#e09a63', edge: '#8a4f21' },
  SATURN: { core: '#efe0a8', edge: '#a68f3c' },
  URANUS: { core: '#63d9dd', edge: '#1c7c81' },
  NEPTUNE: { core: '#7f9bff', edge: '#3a55c8' },
}

const FALLBACK = { core: '#c9ccd2', edge: '#7a7e86' }

/**
 * 球体直径（px）。归一化后再落在 [34, 64] 区间：
 * 最小的水星也看得见，最大的海王星不会撑破 4 列栅格。
 */
export function planetOrbSize(unlockCarbonKg, order = 1) {
  const kg = Number(unlockCarbonKg)
  if (!Number.isFinite(kg) || kg <= 0) {
    // 阈值缺失时按顺序号退一个中性值，绝不返回 NaN（NaN 会让 style 整条失效，
    // 球直接不渲染，比「大小不理想」严重得多）。
    const o = Number(order) || 1
    return 34 + Math.min(20, o * 2)
  }
  const raw = Math.log10(kg) // 10kg→1, 2000kg→3.30
  const t = Math.min(1, Math.max(0, (raw - 1) / 2.3))
  return Math.round(34 + t * 30)
}

/** 三态：'unlocked' | 'next' | 'locked'。 */
export function planetOrbState(planet, nextPlanetCode) {
  if (!planet) return 'locked'
  if (planet.is_unlocked) return 'unlocked'
  if (nextPlanetCode && planet.code === nextPlanetCode) return 'next'
  return 'locked'
}

/** 给模板用的球体样式对象（尺寸 + 渐变色），颜色只跟 code 走。 */
export function planetOrbStyle(planet) {
  if (!planet) return { size: 34, core: FALLBACK.core, edge: FALLBACK.edge }
  const palette = PLANET_PALETTE[planet.code] || FALLBACK
  return {
    size: planetOrbSize(planet.unlock_carbon_kg, planet.order),
    core: palette.core,
    edge: palette.edge,
  }
}

export { PLANET_PALETTE }
