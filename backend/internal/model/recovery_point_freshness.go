package model

import "time"

// ClearedDaysAgoOf 把「最近一次清运时间」换算成「距今多少整天」。
//
// 三条刻意的口径：
//   - nil（从未清运/未登记）→ nil，不返回 0。0 天等于告诉用户「刚清理过」，
//     那是编出来的事实；
//   - 用 now 传入而不是内部取 time.Now()，让调用方与测试都能钉死时间基准；
//   - 按整天向下取整：23 小时算 0 天，36 小时算 1 天——用户看到的是「几天」，
//     不是精确到分钟的时长。
//
// 不在 SQL 里写 DATEDIFF/JULIANDDAY：方言差异会让同一份代码在 sqlite（测试）
// 与 MySQL（生产）上算出不同的天数。
func ClearedDaysAgoOf(last *time.Time, now time.Time) *int {
	if last == nil {
		return nil
	}
	diff := now.Sub(*last)
	if diff < 0 {
		// 时钟漂移或脏数据（清运时间在未来）：按「刚刚」处理，不产出负天数。
		zero := 0
		return &zero
	}
	days := int(diff.Hours() / 24)
	return &days
}

// ApplyFreshness 就地填 ClearedDaysAgo（gorm:"-" 字段，不参与写库）。
func (p *RecoveryPoint) ApplyFreshness(now time.Time) {
	if p == nil {
		return
	}
	p.ClearedDaysAgo = ClearedDaysAgoOf(p.LastClearedAt, now)
}

// ApplyFreshnessAll 批量填新鲜度，供仓储层在查询返回前统一调用。
func ApplyFreshnessAll(points []RecoveryPoint, now time.Time) {
	for i := range points {
		points[i].ApplyFreshness(now)
	}
}
