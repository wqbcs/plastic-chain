package period

import (
	"testing"
	"time"
)

// TestMonth_MidMonthKeepsBoundaries checks the ordinary case: a date in the
// middle of a month yields that month's first instant up to (not including)
// the next month's first instant.
func TestMonth_MidMonthKeepsBoundaries(t *testing.T) {
	now := time.Date(2026, 12, 15, 13, 45, 0, 0, time.Local)
	start, end, label := Month(now)

	if want := time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local); !start.Equal(want) {
		t.Fatalf("start = %v, want %v", start, want)
	}
	if want := time.Date(2027, 1, 1, 0, 0, 0, 0, time.Local); !end.Equal(want) {
		t.Fatalf("end = %v, want %v", end, want)
	}
	if label != "2026-12" {
		t.Fatalf("label = %q, want 2026-12", label)
	}
}

// TestMonth_LastInstantStaysInMonth is the boundary that matters: an order
// verified at 23:30 on the 31st is still this month's plastic. Getting this
// wrong silently drops a whole evening's recycling from the north star once a
// month, which nobody would notice until the yearly review.
func TestMonth_LastInstantStaysInMonth(t *testing.T) {
	now := time.Date(2026, 12, 31, 23, 30, 0, 0, time.Local)
	start, end, _ := Month(now)

	if !now.After(start) || !now.Before(end) {
		t.Fatalf("now %v must fall inside [%v, %v)", now, start, end)
	}
	if end.Year() != 2027 || end.Month() != time.January || end.Day() != 1 {
		t.Fatalf("end = %v, want 2027-01-01 00:00", end)
	}
}

// TestMonth_FirstInstantOfNextMonthIsExcluded pins the half-open contract:
// exactly midnight on the 1st belongs to the new month only.
func TestMonth_FirstInstantOfNextMonthIsExcluded(t *testing.T) {
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.Local)
	start, end, label := Month(now)

	if label != "2027-01" {
		t.Fatalf("label = %q, want 2027-01", label)
	}
	if !now.Equal(start) {
		t.Fatalf("start = %v, want %v", start, now)
	}
	if !now.Before(end) {
		t.Fatalf("now %v must be before %v", now, end)
	}
}

// TestMonth_FebruaryLeapYear covers the shortest month — and a leap one, where
// naive "add 28 days" arithmetic lands a day early.
func TestMonth_FebruaryLeapYear(t *testing.T) {
	now := time.Date(2028, 2, 29, 12, 0, 0, 0, time.Local)
	start, end, _ := Month(now)

	if start.Day() != 1 || start.Month() != time.February {
		t.Fatalf("start = %v, want 2028-02-01", start)
	}
	if end.Day() != 1 || end.Month() != time.March {
		t.Fatalf("end = %v, want 2028-03-01", end)
	}
	if got := end.Sub(start).Hours(); got != 29*24 {
		t.Fatalf("window length = %.0fh, want %dh (leap February)", got, 29*24)
	}
}

// TestMonth_RespectsCallerLocation keeps the window in the caller's zone: the
// dashboard reads "this month" as the operator's month, not UTC's.
func TestMonth_RespectsCallerLocation(t *testing.T) {
	zone := time.FixedZone("UTC+8", 8*3600)
	now := time.Date(2026, 12, 1, 7, 0, 0, 0, zone)
	start, _, _ := Month(now)

	if start.Location() != zone {
		t.Fatalf("start location = %v, want %v", start.Location(), zone)
	}
	if start.Hour() != 0 {
		t.Fatalf("start hour = %d, want 0", start.Hour())
	}
}

// TestLabel makes sure the label helper agrees with Month's label — two
// spellings of the same month must never drift apart.
func TestLabel(t *testing.T) {
	for _, tc := range []struct {
		t    time.Time
		want string
	}{
		{time.Date(2026, 1, 9, 0, 0, 0, 0, time.Local), "2026-01"},
		{time.Date(2026, 12, 31, 23, 59, 0, 0, time.Local), "2026-12"},
		{time.Date(2030, 6, 1, 0, 0, 0, 0, time.Local), "2030-06"},
	} {
		_, _, monthLabel := Month(tc.t)
		if got := Label(tc.t); got != tc.want || monthLabel != tc.want {
			t.Fatalf("Label(%v) = %q / Month label %q, want %q", tc.t, got, monthLabel, tc.want)
		}
	}
}

// TestMonthsBetween_KeepsEmptyMiddleMonths 是月度序列最重要的一条：
// 中间没数据的月份必须留在结果里。折线图跳过死月份就等于把「断了三个月」
// 画成「一路增长」，而这正是月度报表最不该犯的错。
func TestMonthsBetween_KeepsEmptyMiddleMonths(t *testing.T) {
	start := time.Date(2026, 9, 17, 10, 0, 0, 0, time.Local)
	end := time.Date(2026, 12, 3, 8, 0, 0, 0, time.Local)
	windows := MonthsBetween(start, end)

	if len(windows) != 4 {
		t.Fatalf("expected 4 months (Sep..Dec), got %d: %+v", len(windows), windows)
	}
	if windows[0].Label != "2026-09" || windows[3].Label != "2026-12" {
		t.Fatalf("unexpected labels: %s..%s", windows[0].Label, windows[3].Label)
	}
	// 区间端点按「月」取整：起止日各自所在的那一个月都算进来
	if want := time.Date(2026, 9, 1, 0, 0, 0, 0, time.Local); !windows[0].Start.Equal(want) {
		t.Fatalf("first start = %v, want %v", windows[0].Start, want)
	}
	if want := time.Date(2027, 1, 1, 0, 0, 0, 0, time.Local); !windows[3].End.Equal(want) {
		t.Fatalf("last end = %v, want %v", windows[3].End, want)
	}
	// 相邻窗口必须首尾相接，不能有缝也不能重叠
	for i := 1; i < len(windows); i++ {
		if !windows[i].Start.Equal(windows[i-1].End) {
			t.Fatalf("gap between %s and %s", windows[i-1].Label, windows[i].Label)
		}
	}
}

// TestMonthsBetween_ReversesInvertedRange 覆盖调用方传反顺序的情况：
// 报表用 start/end 是用户填的，填反了不该得到空序列。
func TestMonthsBetween_ReversesInvertedRange(t *testing.T) {
	a := time.Date(2026, 1, 5, 0, 0, 0, 0, time.Local)
	b := time.Date(2026, 3, 20, 0, 0, 0, 0, time.Local)
	got := MonthsBetween(b, a)
	if len(got) != 3 || got[0].Label != "2026-01" || got[2].Label != "2026-03" {
		t.Fatalf("expected Jan..Mar, got %+v", got)
	}
}

// TestTrailingMonths_Window 是北极星序列的核心：12 个月、升序、以当月结尾。
func TestTrailingMonths_Window(t *testing.T) {
	now := time.Date(2026, 12, 27, 15, 0, 0, 0, time.Local)
	windows := TrailingMonths(now, 12)

	if len(windows) != 12 {
		t.Fatalf("expected 12 windows, got %d", len(windows))
	}
	if windows[0].Label != "2026-01" || windows[11].Label != "2026-12" {
		t.Fatalf("window = %s..%s, want 2026-01..2026-12", windows[0].Label, windows[11].Label)
	}
	seen := map[string]bool{}
	for _, w := range windows {
		if seen[w.Label] {
			t.Fatalf("duplicate month %s — AddDate 归一化被吃掉了", w.Label)
		}
		seen[w.Label] = true
	}
}

// TestTrailingMonths_MonthEndAnchor 专门钉住那个坑：从 3 月 31 日往回推一个月，
// Go 的 AddDate 会归一化成 3 月 3 日（2 月没有 31 号），如果不先归一到月初，
// 序列里就会出现两个三月、丢掉二月。
func TestTrailingMonths_MonthEndAnchor(t *testing.T) {
	now := time.Date(2026, 3, 31, 23, 0, 0, 0, time.Local)
	windows := TrailingMonths(now, 3)

	wantLabels := []string{"2026-01", "2026-02", "2026-03"}
	if len(windows) != len(wantLabels) {
		t.Fatalf("expected %d windows, got %d", len(wantLabels), len(windows))
	}
	for i, want := range wantLabels {
		if windows[i].Label != want {
			t.Fatalf("windows[%d] = %s, want %s", i, windows[i].Label, want)
		}
	}
}

// TestTrailingMonths_DegenerateCount 守住 count<=0 的边界：返回 nil 而不是 panic
// 或一条空 slice 让调用方以为「有这个月但没数据」。
func TestTrailingMonths_DegenerateCount(t *testing.T) {
	now := time.Now()
	if got := TrailingMonths(now, 0); got != nil {
		t.Fatalf("count=0 should return nil, got %+v", got)
	}
	if got := TrailingMonths(now, -3); got != nil {
		t.Fatalf("count<0 should return nil, got %+v", got)
	}
}
