// 通用展示格式化工具：后端时间字段为 RFC3339 字符串，统一在前台转成本地可读格式。
// 空值 / 非法时间原样返回占位符，避免页面出现 NaN/Invalid Date。

function pad(n: number): string {
  return n < 10 ? `0${n}` : String(n)
}

/**
 * 把公斤数格式化成运营看得懂的样子：整数不带小数，非整数保留两位，
 * 千位以上加分隔符。返回字符串而不是数字，因为模板里要直接贴进 {{ }}。
 * 非数值（undefined / null / NaN）返回「—」：看板上把「没取到」显示成 0
 * 是最容易骗过自己的一种写法。
 */
export function fmtKg(value?: number | null): string {
  if (value === null || value === undefined || Number.isNaN(Number(value))) return '—'
  const n = Number(value)
  const fixed = Number.isInteger(n) ? String(n) : n.toFixed(2)
  return fixed.replace(/\B(?=(\d{3})+(?!\d))/g, ',')
}
/**
 * 把计数量（用户数、订单数、点位数）格式化成整数：千位分隔，不显示小数点。
 * 计数和重量是两种东西——计数加小数位是假精度，重量丢小数位是抹掉半公斤。
 * 非数值返回「—」，理由同 fmtKg。
 */
export function fmtInt(value?: number | null): string {
  if (value === null || value === undefined || Number.isNaN(Number(value))) return '—'
  return String(Math.floor(Number(value))).replace(/\B(?=(\d{3})+(?!\d))/g, ',')
}

/** 把 ISO/RFC3339 时间戳格式化为本地 `YYYY-MM-DD HH:mm`；空值返回空串。 */
export function fmtDateTime(iso?: string | null): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return String(iso)
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}

/** 把 ISO/RFC3339 时间戳格式化为本地 `YYYY-MM-DD`；空值返回空串。 */
export function fmtDate(iso?: string | null): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return String(iso)
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}
