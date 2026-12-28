/**
 * 回收点核验员状态：把「这个点位能不能核销」变成一个可判定的状态。
 *
 * 为什么单独抽出来：核验员是闭环里唯一把「已投递」变成「积分」的角色，
 * 而一个点位没有 contact_phone 时，M 端按手机号查不到点位 → /m/login 必 401，
 * 这条链就静默断在这一格。表格里必须能一眼看出哪些点位是断的。
 */

/**
 * @param {{contact_phone?: string, manager_user_id?: number}} point
 * @returns {{ state: 'bound' | 'half' | 'missing' | 'inactive', label: string, tagType: string, tone: string }}
 *   bound    手机号+管理员都在，可核销
 *   half     只有其中一个：登录会 401 或归属会落到空点位，属配置错误
 *   missing  两个都没有，从来没配过
 *   inactive 点位停用（无论绑定与否都不能核销）
 */
export function verifierStatus(point) {
  const p = point || {}
  const hasPhone = String(p.contact_phone || '').trim() !== ''
  const hasManager = Number(p.manager_user_id || 0) > 0
  const active = String(p.status || 'ACTIVE').toUpperCase() === 'ACTIVE'

  if (!active) {
    return { state: 'inactive', label: '点位停用', tagType: 'info', tone: 'inactive' }
  }
  if (hasPhone && hasManager) {
    return { state: 'bound', label: p.contact_phone, tagType: 'success', tone: 'ok' }
  }
  if (hasPhone || hasManager) {
    // 只有一半是最坏的情况：看起来「配过了」，实际登录或归属一定失败。
    return { state: 'half', label: '绑定不完整', tagType: 'warning', tone: 'warn' }
  }
  return { state: 'missing', label: '未配置', tagType: 'danger', tone: 'bad' }
}

/** 汇总「多少点位还不能核销」，给页面副标题一句话说清整体缺口。 */
export function verifierGap(points) {
  const list = Array.isArray(points) ? points : []
  let bound = 0
  let blocked = 0
  for (const p of list) {
    const s = verifierStatus(p).state
    if (s === 'bound') bound += 1
    else if (s === 'missing' || s === 'half') blocked += 1
  }
  return { total: list.length, bound, blocked }
}

/** 手机号只留数字与可选的 + 前缀，和后台 bindVerifier 的规整口径保持一致。 */
export function normalizePhone(raw) {
  const s = String(raw || '').trim()
  let out = ''
  for (let i = 0; i < s.length; i += 1) {
    const ch = s[i]
    if (ch >= '0' && ch <= '9') out += ch
    else if (ch === '+' && i === 0) out += ch
  }
  return out
}

/** 和后台 isPlausiblePhone 同口径：5-20 位数字，不绑死某个国家的号码规则。 */
export function isPlausiblePhone(raw) {
  const digits = normalizePhone(raw).replace(/^\+/, '')
  if (digits.length < 5 || digits.length > 20) return false
  return /^[0-9]+$/.test(digits)
}
