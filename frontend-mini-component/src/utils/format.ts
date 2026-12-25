// 通用展示格式化工具：后端时间字段为 RFC3339 字符串，统一在前台转成本地可读格式。
// 空值 / 非法时间原样返回占位符，避免页面出现 NaN/Invalid Date。

function pad(n: number): string {
  return n < 10 ? `0${n}` : String(n)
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
