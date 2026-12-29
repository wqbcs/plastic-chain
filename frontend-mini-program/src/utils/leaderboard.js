/**
 * 排行榜的「诚实口径」判定（纯函数，便于测试）。
 *
 * 榜单查询排除 TEST 残留、但保留 DEMO —— 演示库若连演示用户也排除，榜直接空掉，
 * 空榜比假榜更伤（用户点进来看到"暂无数据"，等于告诉他这产品没人用）。
 * 保留就必须说明白，所以这里回答一个问题：这份榜单里到底有没有演示数据。
 */
export function hasDemoEntries(entries) {
  if (!Array.isArray(entries)) return false
  return entries.some((e) => e && e.data_source === 'DEMO')
}

/**
 * 头像缺失时的兜底色相：由 id 派生，同一个人（同一支队）每次都是同一个颜色。
 * 47 这个乘数是挑过的——相邻 id 之间相差约 47°，肉眼能分开，又不至于形成渐变。
 */
export function avatarHue(id) {
  const n = Number(id)
  if (!Number.isFinite(n)) return 0
  return (Math.trunc(n) * 47) % 360
}

/** 兜底色块上的字符：昵称/队名的第一个字；空名字给 '?'，不留空白方块。 */
export function avatarInitial(name) {
  if (typeof name !== 'string' || name.length === 0) return '?'
  return name.charAt(0)
}

/**
 * 前三名返回 1/2/3，其余返回 0 —— 金银铜的唯一判据。
 *
 * 提取到这里的理由（真踩过）：判据写成模板里的三元表达式时，
 * 「前三要不要特殊处理」这件事只能靠读模板猜；抽成纯函数后，
 * 它能被单测钉住，页面改版也不会静默把它丢掉。
 */
export function leaderboardTier(rank) {
  const r = Number(rank)
  if (!Number.isFinite(r) || r < 1 || r > 3) return 0
  return Math.trunc(r)
}

/** 头像底色 class：前三名金银铜，其余统一中性（颜色只说话名次，不再按 id 铺彩虹）。 */
export function leaderboardAvatarClass(rank) {
  const tier = leaderboardTier(rank)
  return ['avatar', 'avatar-block', tier ? 'avatar-block--tier' + tier : 'avatar-block--neutral']
}

/** 三甲小徽 class。 */
export function leaderboardBadgeClass(rank) {
  return ['tier-badge', 'tier-badge--' + leaderboardTier(rank)]
}

/** 榜单行 class：前三名带 tier1..3，当前用户行高亮。 */
export function leaderboardCellClass(entry, currentUserId) {
  const cls = ['rank-cell']
  const tier = leaderboardTier(entry && entry.rank)
  if (tier) cls.push('rank-cell--tier' + tier)
  if (currentUserId != null && entry && entry.user_id === currentUserId) cls.push('rank-current')
  return cls
}

/**
 * 「距上一名还差多少分」—— 排行榜页最该有、原来完全没有的那个数字。
 *
 * 只在算得出来的时候返回差值：上一名必须真的出现在本次返回的 entries 里
 * （按 rank === myRank - 1 精确匹配）。拿「最后一名」或自己估一个差值顶上，
 * 就是在排行榜上说一个不可核验的话 —— 宁可不显示。
 *
 * 返回 null 表示「不该显示」，返回 { diff } 表示可以显示（diff 恒 > 0）。
 */
export function leaderboardGapToPrev(myRank, myScore, entries) {
  const rank = Number(myRank)
  const score = Number(myScore)
  if (!Number.isFinite(rank) || !Number.isFinite(score) || rank <= 1) return null
  if (!Array.isArray(entries) || entries.length === 0) return null
  const prev = entries.find((e) => e && Number(e.rank) === rank - 1)
  if (!prev) return null
  const prevScore = Number(prev.score)
  if (!Number.isFinite(prevScore)) return null
  const diff = prevScore - score
  if (!Number.isFinite(diff) || diff <= 0) return null
  return { diff, prevUserId: prev.user_id, prevNickname: prev.nickname || '' }
}
