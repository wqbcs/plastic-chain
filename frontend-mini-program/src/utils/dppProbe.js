/**
 * 公共核验（不需要账号）的判定逻辑。
 *
 * 抽成纯函数的原因：这是「可信」这一侧唯一对外的判断，
 * 三态（有效 / 被改动 / 查不到）出错比样式出错严重得多 —— 把 invalid 说成 unknown，
 * 等于替一次篡改打掩护。
 */

/** 批次号归一：去空格、转大写。扫码枪与手输会带来尾随空格。 */
export function normalizeBatch(raw) {
  return String(raw == null ? '' : raw).trim().toUpperCase()
}

/**
 * 把 /dpp/:batch/verify 的响应翻成三态。
 * @returns {'valid'|'invalid'|'unknown'}
 *
 * 只认服务端明确给出的三态字段；字段缺失一律算 unknown，
 * 不能因为「没有 false」就当成真 —— 这正是空数据掩盖错误的翻版。
 */
export function probeVerdict(result) {
  if (!result || typeof result !== 'object') return 'unknown'
  const seal = result.seal_valid
  const content = result.content_valid
  // 必须显式是布尔真，任一为 false 或缺失都判无效/未知。
  if (seal === true && content === true) return 'valid'
  if (seal === false || content === false) return 'invalid'
  return 'unknown'
}

/** 结果摘要：给页面显示用的两个布尔值，缺失按 null 表示「服务端没说」。 */
export function probeDetail(result) {
  if (!result || typeof result !== 'object') return null
  return {
    seal: typeof result.seal_valid === 'boolean' ? result.seal_valid : null,
    content: typeof result.content_valid === 'boolean' ? result.content_valid : null,
    algo: typeof result.seal_algo === 'string' ? result.seal_algo : '',
    batch: result.dpp && typeof result.dpp === 'object' ? String(result.dpp.batch_no || '') : '',
  }
}
