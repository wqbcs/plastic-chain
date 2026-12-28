// 月度序列的「起点注解」：把「尚未开始」和「真的零回收」分开。
//
// 为什么要单独一个函数：序列是 12 个固定桶，平台还没上线的月份也是 0，
// 折线图上两者长得一模一样。判定逻辑藏在组件的 computed 里就只能靠人眼验，
// 挪成纯函数后可以直接测边界（没有起点、起点在窗口之前、起点不在窗口里）。
//
// 入参用后端原样给的字符串（"YYYY-MM"），定长且高位在前，可以直接比大小。
export function buildSeriesStartNote(startedMonth, series) {
  const started = typeof startedMonth === 'string' ? startedMonth.trim() : ''
  if (!started) return ''
  const months = Array.isArray(series) ? series : []
  if (months.length === 0) return ''

  const firstMonth = months[0] && months[0].month
  if (!firstMonth) return ''
  // 起点在窗口之前（或正好是第一桶）：这 12 个月都是有业务的，不需要注解，
  // 否则会变成「每张图都挂一句免责」的噪声。
  if (started <= firstMonth) return ''
  // 起点不在窗口里（例如数据窗口被改过、或后端给了未来的月份）：宁可不显示，
  // 也不要标在一个找不到的刻度上。
  if (!months.some((p) => p && p.month === started)) return ''

  return `折线从 ${started} 起才有已核验记录；此前的 0 表示「尚未开始」，不是零回收。`
}
