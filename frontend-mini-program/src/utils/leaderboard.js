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
