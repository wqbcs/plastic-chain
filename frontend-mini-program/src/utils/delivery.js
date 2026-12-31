/**
 * 投递记录（用户自己的回收订单）展示口径。
 *
 * 为什么单独抽一层：投递之后到核验之间有一段「真空期」——货交了，页面上什么都看不到，
 * 只有余额变了才知道发生过什么。这段真空期是整条链路里唯一没有界面的环节，
 * 而这几个判断（状态文案、核销码是否过期、汇总数字）都是纯计算，可单测。
 */

/** 后端订单状态：PENDING_VERIFY / VERIFIED / REJECTED（其余视为未知，如实显示原始值）。 */
export function deliveryStatusMeta(status) {
  const s = String(status || '').toUpperCase()
  if (s === 'PENDING_VERIFY') {
    return { state: 'pending', labelKey: 'deliveries.status_pending', tone: 'warn', tagType: 'warning' }
  }
  if (s === 'VERIFIED') {
    return { state: 'verified', labelKey: 'deliveries.status_verified', tone: 'ok', tagType: 'success' }
  }
  if (s === 'REJECTED') {
    return { state: 'rejected', labelKey: 'deliveries.status_rejected', tone: 'bad', tagType: 'danger' }
  }
  // EXPIRED：核销码过期太久、系统已自动关单。它不是「未通过」（没人判它错），
  // 也不该继续算「待核验」（已经放弃了），所以单独一档：已关闭。
  if (s === 'EXPIRED') {
    return { state: 'expired', labelKey: 'deliveries.status_expired', tone: 'muted', tagType: 'default' }
  }
  // 未知状态不猜：不给它编一个中文，保留原始值让用户/我们都能看出后端多了个状态。
  // tagType 置空串而不是 'default'：Vant Tag 只认 primary/success/warning/danger，
  // 传未知值不会报错，只会悄悄丢掉样式——又是一次「写错了也看不出来」的静默失效。
  return { state: 'unknown', labelKey: '', raw: s || '—', tone: 'muted', tagType: '' }
}

/** 结构化驳回理由码 → 申诉词条后缀（与后端 model.Appeal 四类枚举对齐）。 */
export function rejectReasonKey(code) {
  const map = {
    MATERIAL_MISMATCH: 'material',
    WEIGHT_DIFF: 'weight',
    NOT_OFFSITE: 'not_offsite',
    OTHER: 'other',
  }
  return map[String(code || '').toUpperCase()] || 'other'
}

/**
 * 核销码格式化：后端给 6 位数字，念起来/抄下来时中间断开更不容易错。
 * 非 6 位（历史数据、变更后的长度）原样返回，不硬套分组。
 */
export function formatVerifyCode(code) {
  const raw = String(code == null ? '' : code).trim()
  if (!raw) return ''
  if (!/^\d{6}$/.test(raw)) return raw
  return `${raw.slice(0, 3)} ${raw.slice(3)}`
}

/**
 * 核销码是否已过期。到期时间缺失或非法时按「未过期」处理：
 * 宁可让用户试着出示，也不要因为时间解析失败告诉他一笔有效订单已作废。
 */
export function isVerifyCodeExpired(expiresAt, nowMs = Date.now()) {
  if (!expiresAt) return false
  const t = new Date(expiresAt).getTime()
  if (!Number.isFinite(t)) return false
  return nowMs > t
}

/** 汇总：待核验笔数、已核验笔数与重量、待落账积分（给页面顶部一句话说清现状）。 */
export function summarizeDeliveries(items, nowMs = Date.now()) {
  const list = Array.isArray(items) ? items : []
  let pendingCount = 0
  // 待核验里还分两种：码还有效（真能拿去核销）、码已过期（不换码就白跑）。
  // 头部如果把两者合成一个「待核验 8」，学生第一眼读成「8 单都在流程里」，
  // 而实际上 8 张码全过期了 —— 这和 M 端待核验队列「只数有效单」是同一把尺子。
  let pendingActiveCount = 0
  let pendingCodeExpiredCount = 0
  let verifiedCount = 0
  let verifiedKg = 0
  let rejectedCount = 0
  let expiredCount = 0
  let pendingPoints = 0
  for (const o of list) {
    const s = deliveryStatusMeta(o && o.status).state
    const kg = Number((o && (o.weight_kg ?? 0)) || 0)
    if (s === 'pending') {
      pendingCount += 1
      pendingPoints += Number((o && (o.pending_points ?? 0)) || 0)
      if (isVerifyCodeExpired(o && o.verify_code_expires_at, nowMs)) {
        pendingCodeExpiredCount += 1
      } else {
        pendingActiveCount += 1
      }
    } else if (s === 'verified') {
      verifiedCount += 1
      if (Number.isFinite(kg)) verifiedKg += kg
    } else if (s === 'rejected') {
      rejectedCount += 1
    } else if (s === 'expired') {
      // 已关闭的单既不是待核验也不是未通过：算进 pending 会让「还有几单在等」
      // 永久虚高，把用户往回收点白跑一趟。
      expiredCount += 1
    }
  }
  return {
    total: list.length,
    pendingCount,
    pendingActiveCount,
    pendingCodeExpiredCount,
    verifiedCount,
    rejectedCount,
    expiredCount,
    verifiedKg: Math.round(verifiedKg * 100) / 100,
    pendingPoints: Math.round(pendingPoints),
  }
}

/** 按创建时间倒序；时间缺失/非法的排到最后而不是排第一（NaN 比较会让排序塌掉）。 */
export function sortByCreatedDesc(items) {
  const list = Array.isArray(items) ? items : []
  const ts = (o) => {
    const t = new Date((o && o.created_at) || 0).getTime()
    return Number.isFinite(t) ? t : -Infinity
  }
  return [...list].sort((a, b) => ts(b) - ts(a))
}

/**
 * 把续期接口的返回值并回订单对象（就地更新，返回同一对象引用）。
 *
 * 为什么单独抽出来：新码必须立刻显示在用户正盯着的那张卡上，任何一次「整页刷新」
 * 都会让他以为按钮没生效而重复点，每多点一次就多作废一张码。合并规则（新码优先、
 * 缺失时保留旧值）是可单测的逻辑，不该埋在组件里。
 *
 * 兼容 verification_code 这个别名：核销路径用的是 verification_code，
 * 续期接口用的是 verify_code，两个字段名在系统里同时存在，不做猜测式覆盖。
 */
export function applyRenewedCode(order, payload) {
  if (!order || !payload) return order
  const code = payload.verify_code || payload.verification_code
  if (code) order.verify_code = code
  if (payload.verify_code_expires_at) order.verify_code_expires_at = payload.verify_code_expires_at
  return order
}
