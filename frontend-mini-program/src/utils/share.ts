/**
 * 社交分享工具函数（P2 邀请裂变）。
 *
 * 小程序分享落地页固定为 Home，邀请人 id 以 query 参数 inviter 携带，
 * 被邀请人进入后读取该参数并调用 bindInvite 建立关系。
 */

const SHARE_LANDING = '/pages/Home/Home'

/**
 * 构建分享落地路径，携带 inviter=<userId>。
 * userId 为空时返回不带参数的落地页根路径。
 * @param userId 邀请人 id（字符串 / 数字 / 空）
 * @returns 落地页路径（含或不含 inviter 参数）
 */
export function buildSharePath(userId?: string | number | null): string {
  if (userId === undefined || userId === null || userId === '') {
    return SHARE_LANDING
  }
  return `${SHARE_LANDING}?inviter=${encodeURIComponent(String(userId))}`
}

/**
 * 从页面 query 中解析邀请人 id（兼容 inviter / inviterId 两种键名）。
 * @param query 页面参数对象
 * @returns 邀请人 id 字符串，无则空串
 */
export function parseInviter(query?: Record<string, unknown> | null): string {
  if (!query) return ''
  const raw = query.inviter !== undefined ? query.inviter : query.inviterId
  if (raw === undefined || raw === null || raw === '') return ''
  return String(raw)
}
