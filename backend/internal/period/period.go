// Package period centralises calendar windows used by product metrics.
//
// 为什么单独一个包：北极星指标（月度循环塑料总重量）同时出现在三个地方 ——
// 后台看板接口、Prometheus gauge、以及将来可能的周报导出。如果每处各写一遍
// `time.Date(y, m, 1, ...)`，早晚会有一处忘了 AddDate 造成「月份双计」或
// 「跨月少算一天」，而这种错在数字上只差零点几个百分点，没人看得见。
//
// 这里只做一件事：给定一个时刻，返回它所在自然月的半开区间 [start, end)
// 与稳定标签。业务含义（算哪张表、算哪种状态）不在这里。
package period

import (
	"fmt"
	"time"
)

// Month returns the half-open window [start, end) of the calendar month
// containing now, in now's own location, plus a "2006-01" style label.
//
// 半开区间是刻意的：右端点属于下个月。用闭区间（<=）会让整点落在月初
// 零点的那条订单同时计入两个月。
//
// 时区取 now 的 Location，而不是硬编码 UTC：用户看到的「本月」是他本地
// 的月份，兰州与洛杉矶的月初差 15 小时，用 UTC 切月会让月底的几个小时
// 落到不该落的月份里。
func Month(now time.Time) (start, end time.Time, label string) {
	start = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	// AddDate 而不是 start.Add(30*24h)：后者在夏令时切换的月份会偏移一小时。
	end = start.AddDate(0, 1, 0)
	return start, end, start.Format("2006-01")
}

// MonthWindow 是一个已经算好的自然月，供「连续 N 个月」这类序列使用。
type MonthWindow struct {
	Label string
	Start time.Time
	End   time.Time
}

// MonthsBetween returns every calendar month touched by [start, end], oldest
// first. Both endpoints are inclusive at month granularity: a range ending
// 2026-12-03 still includes 2026-12.
//
// 空的月份必须出现在结果里 —— 折线图跳过没数据的月份，会让「中间断了三个月」
// 看起来像「一路平稳增长」，这正是月度报表最不该犯的错。
func MonthsBetween(start, end time.Time) []MonthWindow {
	if end.Before(start) {
		start, end = end, start
	}
	cur, _, _ := Month(start)
	last, _, _ := Month(end)
	out := make([]MonthWindow, 0, 12)
	for !cur.After(last) {
		_, windowEnd, label := Month(cur)
		out = append(out, MonthWindow{Label: label, Start: cur, End: windowEnd})
		cur = cur.AddDate(0, 1, 0)
	}
	return out
}

// TrailingMonths returns the `count` most recent calendar months ending with
// the one containing now, oldest first. count < 1 yields nil.
//
// 实现刻意先归一到「月初」再 AddDate：直接对月末做 AddDate(0, -1, 0) 会被
// Go 归一化坑到（3 月 31 日减一个月 = 2 月 31 日 → 3 月 3 日），结果同一
// 个月在序列里出现两次、另外一个整月消失。归一到 1 号之后每一步都落在当月。
func TrailingMonths(now time.Time, count int) []MonthWindow {
	if count < 1 {
		return nil
	}
	anchor, _, _ := Month(now)
	first := anchor.AddDate(0, -(count - 1), 0)
	return MonthsBetween(first, anchor)
}

// Label renders the "2006-01" label of the month containing t. Handy for
// naming a series point or a cache key without recomputing the window.
func Label(t time.Time) string {
	return fmt.Sprintf("%04d-%02d", t.Year(), int(t.Month()))
}
