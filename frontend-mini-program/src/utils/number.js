/**
 * 数字展示口径的单一真相源。
 *
 * 为什么要有这个文件：`toFixed` 原来在 5 个页面里各写了一份，实现几乎一样，
 * 但「取不到值时显示什么」分成两派 —— 有的返回 '0'，有的返回 '0.00'。
 * 于是同一件事（字段缺失）在不同页面长得不一样，而 '0' 这种兜底本身就在说假话：
 * 「今天没数据」和「今天真是 0」被显示成同一个东西。
 *
 * 这里的规则只有一条：非数值一律给 '—'。真要显示 0，就传 0 进来。
 */

/** 千位分隔（只作用于整数部分，不动小数）。 */
function groupThousands(text) {
  return text.replace(/\B(?=(\d{3})+(?!\d))/g, ',')
}

/**
 * 保留 digits 位小数；非数值返回 '—'。
 * 与原生 toFixed 的差别只有这一个：不再把 null / undefined / NaN 洗成 0。
 */
export function toFixed(value, digits = 2) {
  const n = Number(value)
  // Number(null) === 0、Number('') === 0 —— 这两种「空」不该被当成真的 0
  if (value === null || value === undefined || value === '' || !Number.isFinite(n)) return '—'
  return groupThousands(n.toFixed(digits))
}

/**
 * 公斤数：固定两位小数 + 千分位。
 * 后端 decimal→float 会带出 1.1000000000000001 这种尾巴，直接插值就会上屏。
 */
export function fmtKg(value) {
  return toFixed(value, 2)
}

/** 计数量：整数 + 千分位（计数加小数位是假精度）。 */
export function fmtInt(value) {
  const n = Number(value)
  if (value === null || value === undefined || value === '' || !Number.isFinite(n)) return '—'
  return groupThousands(String(Math.floor(n)))
}

/**
 * 带正负号的数（积分增减这类）：正数补 '+'，负数自带 '-'，缺失仍是 '—'。
 * 页面原来写成 `'+' + toFixed(x)`，一旦 x 缺失就印出「+—」——
 * 符号和数字得由同一个函数负责，才不会出现这种半截拼接。
 */
export function fmtSigned(value, digits = 0) {
  const text = toFixed(value, digits)
  if (text === '—') return text
  return text.startsWith('-') ? text : `+${text}`
}

/**
 * 自然单位量（相当于几棵树、几度电、几百公斤库存）：最多 digits 位小数，去尾零。
 * 「1 棵树」不写成「1.00 棵」——这里没有精度要求，只有可读性要求。
 * 仍然守同一条规则：取不到值给 '—'。
 */
export function fmtTrim(value, digits = 1) {
  if (value === null || value === undefined || value === '') return '—'
  const n = Number(value)
  if (!Number.isFinite(n)) return '—'
  // 先定点再 parse 回去，顺手削掉 0.1+0.2 这类尾巴
  return groupThousands(String(Number(n.toFixed(digits))))
}
