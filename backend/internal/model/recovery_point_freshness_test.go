package model

import (
	"testing"
	"time"
)

func iptr(v int) *int { return &v }

func timePtr(t time.Time) *time.Time { return &t }

func TestClearedDaysAgoOf_NilWhenNeverCleared(t *testing.T) {
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.Local)
	if got := ClearedDaysAgoOf(nil, now); got != nil {
		t.Fatalf("nil last_cleared_at 应返回 nil（不编造 0 天），实际 %v", *got)
	}
}

func TestClearedDaysAgoOf_FloorByWholeDay(t *testing.T) {
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.Local)
	cases := []struct {
		name string
		ago  time.Duration
		want int
	}{
		{"刚清运 1 小时 → 0 天", time.Hour, 0},
		{"23 小时 → 0 天（不满一天）", 23 * time.Hour, 0},
		{"25 小时 → 1 天", 25 * time.Hour, 1},
		{"整 6 天 → 6 天", 6 * 24 * time.Hour, 6},
		{"6 天零 23 小时 → 6 天", 6*24*time.Hour + 23*time.Hour, 6},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			last := now.Add(-c.ago)
			got := ClearedDaysAgoOf(&last, now)
			if got == nil {
				t.Fatal("非 nil 输入不应返回 nil")
			}
			if *got != c.want {
				t.Fatalf("want %d, got %d", c.want, *got)
			}
		})
	}
}

func TestClearedDaysAgoOf_FutureClampedToZero(t *testing.T) {
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.Local)
	last := now.Add(3 * time.Hour) // 脏数据/时钟漂移
	got := ClearedDaysAgoOf(&last, now)
	if got == nil || *got != 0 {
		t.Fatalf("未来时间应夹到 0，实际 %v", got)
	}
}

func TestApplyFreshness_AndAll(t *testing.T) {
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.Local)
	fresh := now.Add(-2 * time.Hour)
	points := []RecoveryPoint{
		{Name: "a", LastClearedAt: timePtr(now.Add(-50 * time.Hour))},
		{Name: "b", LastClearedAt: timePtr(fresh)},
		{Name: "c"}, // 从未清运
	}
	ApplyFreshnessAll(points, now)
	if points[0].ClearedDaysAgo == nil || *points[0].ClearedDaysAgo != 2 {
		t.Fatalf("a: want 2, got %v", points[0].ClearedDaysAgo)
	}
	if points[1].ClearedDaysAgo == nil || *points[1].ClearedDaysAgo != 0 {
		t.Fatalf("b: want 0, got %v", points[1].ClearedDaysAgo)
	}
	if points[2].ClearedDaysAgo != nil {
		t.Fatalf("c: want nil, got %v", *points[2].ClearedDaysAgo)
	}
	// 单点入口与批量入口必须一致。
	single := RecoveryPoint{LastClearedAt: timePtr(now.Add(-50 * time.Hour))}
	single.ApplyFreshness(now)
	if single.ClearedDaysAgo == nil || *single.ClearedDaysAgo != *points[0].ClearedDaysAgo {
		t.Fatal("ApplyFreshness 与 ApplyFreshnessAll 结果不一致")
	}
	// nil 指针调用不应 panic。
	var nilPoint *RecoveryPoint
	nilPoint.ApplyFreshness(now)
}

func TestClearedDaysAgoOf_KeepsPointerDistinct(t *testing.T) {
	// 每个点位拿到独立指针，避免共用同一个 int 地址后续被覆写。
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.Local)
	a := timePtr(now.Add(-24 * time.Hour))
	b := timePtr(now.Add(-24 * time.Hour))
	ga, gb := ClearedDaysAgoOf(a, now), ClearedDaysAgoOf(b, now)
	if ga == gb {
		t.Fatal("两次调用不应返回同一指针")
	}
	*ga = 99
	if *gb != 1 {
		t.Fatalf("修改一个结果污染了另一个：%d", *gb)
	}
}
