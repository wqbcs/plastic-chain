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
