/**
 * 材质码 → 展示名 的单一真相源。
 *
 * 为什么要有这个文件：`materialLabel(code)` 原来在 HomeFeed / MyDeliveries /
 * VerifyPending 三个页面里各写一份，逻辑一模一样（拼 `feed.material.<CODE>`
 * 键，查不到就回落原始码），靠三份拷贝保持一致。AICapture 和溯源页更直接——
 * 把 `material_type` 裸插值上屏，中文用户看到的是一个英文代号。
 *
 * 这里只做一件事：给定材质码和 t()，返回该给用户看的字。兜底文案（比如
 * 「未知材质」）各页面自己的措辞不同，由调用方传进来，不在这里统一。
 */

/** 材质码 → 词条键。空码返回空串，让调用方自己决定显示什么。 */
export function materialKey(code) {
  return code ? `feed.material.${code}` : ''
}

/**
 * 材质展示名。
 * @param {string} code 材质码（PET / HDPE / PP …）
 * @param {(key: string) => string} t i18n 取词函数
 * @param {string} [fallbackText] 空码时显示的字；不传就返回空串
 * @returns {string} 有词条用词条，没词条回落原始码（比显示「未知」更可信）
 */
export function materialLabel(code, t, fallbackText = '') {
  if (!code) return fallbackText
  const key = materialKey(code)
  const label = t(key)
  // t() 查不到时原样返回键名 —— 这是「缺词条」的信号，不是译文
  return label === key ? String(code) : label
}

/** 可接受材质列表（后端用逗号拼成一串，如 "PET,PP"）→ 展示名数组。 */
export function materialsLabelList(csv, t) {
  if (!csv) return []
  return String(csv)
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)
    .map((code) => materialLabel(code, t))
}
