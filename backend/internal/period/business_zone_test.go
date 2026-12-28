package period

// 业务日历时区的边界：服务跑在任意 TZ 的机器上，「今天」「本周」都必须是
// 北京那一本日历上的今天/本周。这组用例用的是固定 UTC 时刻，因此在任何
// 宿主机时区下运行结果都相同 —— 如果哪天有人把 BusinessZone 改回
// time.Local，在 UTC 机器上跑 CI 会立刻红。

import (
	"testing"
	"time"
)

// TestDay_IsBusinessCalendarDay 证明「北京 04:00 与 23:59 同一天，北京 00:00 才翻页」。
func TestDay_IsBusinessCalendarDay(t *testing.T) {
	// 2026-12-27T20:00Z = 北京 2026-12-28 04:00
	now := time.Date(2026, 12, 27, 20, 0, 0, 0, time.UTC)
	start, end := Day(now)

	// 日界在北京 12-28 00:00 = UTC 12-27 16:00
	if want := time.Date(2026, 12, 27, 16, 0, 0, 0, time.UTC); !start.Equal(want) {
		t.Fatalf("start = %v, want %v", start.UTC(), want)
	}
	if want := time.Date(2026, 12, 28, 16, 0, 0, 0, time.UTC); !end.Equal(want) {
		t.Fatalf("end = %v, want %v", end.UTC(), want)
	}
	// 半开区间：右端点不属于今天
	if !now.Before(end) || now.Before(start) {
		t.Fatalf("now %v 必须落在 [start, end) 内", now.UTC())
	}
}

// TestDay_LateEveningStaysInSameDay 钉住那个最容易错的边界：
// 北京 23:59 的投递还属于今天，不能因为「UTC 已经是明天」就被划到明天。
func TestDay_LateEveningStaysInSameDay(t *testing.T) {
	// 北京 2026-12-28 23:59 = UTC 12-28 15:59
	now := time.Date(2026, 12, 28, 15, 59, 0, 0, time.UTC)
	start, end := Day(now)
	if !now.Before(end) {
		t.Fatalf("北京 23:59 应该落在今天窗口内，end = %v", end.UTC())
	}
	if got := now.In(BusinessZone).Format("2006-01-02"); got != "2026-12-28" {
		t.Fatalf("业务日 = %s, want 2026-12-28", got)
	}
	_ = start
}

// TestWeek_StartsMonday 周界按周一 00:00 起算（与首页「本周减碳」同口径）。
func TestWeek_StartsMonday(t *testing.T) {
	// 北京 2026-12-28 是周一
	now := time.Date(2026, 12, 28, 9, 0, 0, 0, BusinessZone)
	start, end := Week(now)

	if got := start.In(BusinessZone).Format("2006-01-02 15:04"); got != "2026-12-28 00:00" {
		t.Fatalf("周起点 = %s, want 2026-12-28 00:00", got)
	}
	if got := end.In(BusinessZone).Format("2006-01-02 15:04"); got != "2027-01-04 00:00" {
		t.Fatalf("周终点 = %s, want 2027-01-04 00:00", got)
	}
	// 周日 23:59 仍属本周
	sunday := time.Date(2027, 1, 3, 23, 59, 0, 0, BusinessZone)
	s2, _ := Week(sunday)
	if !s2.Equal(start) {
		t.Fatalf("周日应属同一周，got start %v", s2.In(BusinessZone))
	}
}

// TestDateLabel_UsesBusinessDay 玩法里的「自然日」字符串与 Day 同源。
func TestDateLabel_UsesBusinessDay(t *testing.T) {
	// UTC 12-27 20:00 在北京已是 12-28
	now := time.Date(2026, 12, 27, 20, 0, 0, 0, time.UTC)
	if got := DateLabel(now); got != "2026-12-28" {
		t.Fatalf("DateLabel = %s, want 2026-12-28（北京时间）", got)
	}
}

// TestBusinessZone_HasNoDST 东八区没有夏令时：任何一天的窗口都恰好 24 小时。
// 用 time.LoadLocation 的 IANA 时区会随 tzdata 版本变化，FixedZone 不会。
func TestBusinessZone_HasNoDST(t *testing.T) {
	for _, m := range []time.Month{1, 3, 6, 11} {
		now := time.Date(2026, m, 15, 12, 0, 0, 0, BusinessZone)
		start, end := Day(now)
		if d := end.Sub(start); d != 24*time.Hour {
			t.Fatalf("%v: 窗口长度 %v, want 24h", m, d)
		}
	}
}
