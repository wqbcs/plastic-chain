/**
 * verifyStock.js - 「登记库存」这一屏的数据判断（M 端）
 *
 * 抽成纯函数的原因：这一屏原来只有一个裸输入框，回收员看不到点位当前库存、
 * 日容量和上次清运时间，判断「还收不收得下」全靠感觉。把这些取数规则
 * 从模板里拿出来单独测，才能保证：
 *   - 库存读不到时说「暂不可用」，而不是印一个 0；
 *   - 容量为 0 或缺失时不除零、不编造；
 *   - 超容量只提醒、不判断「禁止入库」。
 *
 * 数据来自 /m/point（按令牌查自己绑的那个点位）。早先想过复用 C 端
 * GET /recovery-points，但那条查询只返回 REAL 数据源的点位，演示点被过滤掉，
 * 而演示环境里核验员绑的恰好是演示点，页面于是永远显示「暂不可用」。
 */

/** 数值化：只认有限数，其余按缺失处理。
 * 注意 Number(null) === 0、Number('') === 0 —— 直接 Number 化会把「没有这个字段」
 * 变成「库存 0 kg」，正是这一屏最不能说谎的地方，所以先排除空值。 */
function num(v) {
  if (v === null || v === undefined || v === '') return null
  const n = Number(v)
  return Number.isFinite(n) ? n : null
}

/** 当前库存文案：读不到就明说不可用，绝不显示 0 kg 让人以为空仓。 */
export function stockHeadline(point, state, t) {
  if (state === 'loading') return t('verifyStock.stock_loading')
  const kg = point ? num(point.current_stock_kg) : null
  if (kg === null) return t('verifyStock.stock_unknown')
  return t('verifyStock.stock_now', { value: formatKg(kg) })
}

/** 日容量：缺失或 0 时不显示（0 容量的点本身是配置问题，不该在核验员屏幕上编一个数字）。 */
export function capacityHeadline(point, t) {
  const cap = point ? num(point.capacity_per_day_kg) : null
  if (!cap || cap <= 0) return ''
  return t('verifyStock.capacity', { value: formatKg(cap) })
}

/** 上次清运：没有记录就说「尚未清运过」，有就按天数说；天数缺失则整行不显示。 */
export function clearedHeadline(point, t) {
  if (!point) return ''
  const days = num(point.cleared_days_ago)
  if (days === null || days < 0) return t('verifyStock.never_cleared')
  if (!point.last_cleared_at && days === null) return t('verifyStock.never_cleared')
  return t('verifyStock.cleared_days', { days: Math.round(days) })
}

/**
 * 本次入库后会不会超过日容量。只在「能算出总重且确实超了」时返回文案，
 * 否则返回空串 —— 不要把「数据不全」当成「已超容量」来吓人。
 */
export function overCapacityOf(point, weightInput, t) {
  const kg = num(weightInput)
  if (kg === null || kg <= 0) return ''
  const stock = point ? num(point.current_stock_kg) : null
  const cap = point ? num(point.capacity_per_day_kg) : null
  if (stock === null || !cap || cap <= 0) return ''
  const total = stock + kg
  if (total <= cap) return ''
  return t('verifyStock.over_capacity', { total: formatKg(total), cap: formatKg(cap) })
}

/** 入库成功后的回显：说清「这次入了多少」和「现在一共有多少」。 */
export function afterSubmitText(kg, point, t) {
  const added = num(kg)
  if (added === null) return ''
  const stock = point ? num(point.current_stock_kg) : null
  if (stock === null) return t('verifyStock.success')
  return t('verifyStock.after_submit', { kg: formatKg(added), stock: formatKg(stock) })
}

/** 公斤数只留最多一位小数，去掉无意义的 .0（13.50 → 13.5，12.00 → 12）。 */
export function formatKg(v) {
  const n = num(v)
  if (n === null) return '—'
  const fixed = Math.round(n * 10) / 10
  return Number.isInteger(fixed) ? String(fixed) : fixed.toFixed(1)
}
