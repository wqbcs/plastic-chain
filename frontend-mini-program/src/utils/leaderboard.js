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
