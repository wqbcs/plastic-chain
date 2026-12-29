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

  // 图上已经从起点开画（图表不再画起点之前的空桶），所以这句不能再说「此前的 0」——
  // 那段落上根本没有刻度，指向一个不存在的位置只会让人去找。
  return `折线从 ${started} 起才有已核验记录；更早的月份平台尚未开始，图上不再画出。`
}

/**
 * 把 12 桶序列按「起点月份」切成两段，供折线画成两种线型。
 *
 * 为什么不能只靠那句注解：注解在图表下方，而运营看图时眼睛在线上。图上的前段
 * 只要还是实线，它读起来就和「回收量掉到 0」完全一样。所以前段要变成灰色虚线 +
 * 空心点，正式段才是品牌色实线。
 *
 * 返回 { cut, before, live }：
 *   cut    —— 起点在序列里的下标；-1 表示「整段都是已开始在跑的」，图上不必分段
 *   before —— 前段数据：cut 之前的桶保留原值（通常是 0），cut 之后全部 null（不画）
 *   live   —— 正式段数据：cut 之前全部 null，从 cut 起保留原值
 * 两段都用 `connectNulls:false`，交界处自然断开，不会出现「从 0 平滑爬升」的假象。
 */
export function splitSeriesAtStart(startedMonth, series) {
  const months = Array.isArray(series) ? series : []
  const values = months.map((p) => (p && typeof p.kg === 'number' ? p.kg : 0))
  const empty = { cut: -1, before: [], live: values.slice() }

  const started = typeof startedMonth === 'string' ? startedMonth.trim() : ''
  if (!started || months.length === 0) return empty

  const cut = months.findIndex((p) => p && p.month === started)
  // 起点不在窗口里（窗口被改过、或给了未来月份）：宁可不分段，也不要切在一个
  // 找不到的刻度上 —— 那会把整条线画丢。
  if (cut <= 0) return empty

  return {
    cut,
    before: values.map((v, i) => (i < cut ? v : null)),
    live: values.map((v, i) => (i >= cut ? v : null)),
  }
}
