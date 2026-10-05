package engagement

import (
	"sort"
	"time"
)

// StreakConfig controls how forgiving a streak is. A fragile streak (break on
// one missed day) is the single biggest driver of post-novelty churn, so the
// defaults deliberately tolerate one missed day AND banked freezes.
type StreakConfig struct {
	// GracePeriod is the maximum inactivity window after the last activity
	// during which the streak is still considered alive. 36h tolerates exactly
	// one missed calendar day.
	GracePeriod time.Duration
	// FreezeBudget is the number of bankable freezes a user holds; each freeze
	// extends the effective grace by 24h (see EffectiveGrace). The service
	// tracks freezesLeft per user and passes the resulting grace in.
	FreezeBudget int
}

// DefaultStreakConfig returns the resilience-first defaults.
func DefaultStreakConfig() StreakConfig {
	return StreakConfig{GracePeriod: 36 * time.Hour, FreezeBudget: 2}
}

// EffectiveGrace returns the total tolerated inactivity window given remaining
// freezes: each freeze extends grace by 24h. Pure and side-effect free.
func EffectiveGrace(cfg StreakConfig, freezesLeft int) time.Duration {
	if freezesLeft < 0 {
		freezesLeft = 0
	}
	return cfg.GracePeriod + time.Duration(freezesLeft)*24*time.Hour
}

// StreakState is the computed streak for a user.
type StreakState struct {
	// Current is the number of consecutive active days ending at the latest
	// activity (0 if broken).
	Current int
	// Longest is the best run ever observed.
	Longest int
	// Broken reports whether the streak lapsed beyond the effective grace
	// window (motivation-reset state that the UI must handle gracefully).
	Broken bool
}

func truncateDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func dayIdx(t time.Time) int64 {
	return truncateDay(t).Unix() / 86400
}

// dayEntry pairs a day index with a representative (latest) timestamp, so grace
// math can use the raw time while run math uses whole-day indices.
type dayEntry struct {
	idx int64
	t   time.Time
}

// ComputeStreak derives the current + longest streak from a user's activity
// timestamps. It is pure: the caller supplies `now` and an effective grace
// (already including any banked freezes via EffectiveGrace). Days are
// de-duplicated; the current run counts consecutive calendar days backward from
// the latest activity. A streak is Broken only when the gap from the last
// activity exceeds the grace window — one missed day never silently zeroes it.
func ComputeStreak(activityDays []time.Time, now time.Time, cfg StreakConfig) StreakState {
	if len(activityDays) == 0 {
		return StreakState{}
	}
	seen := map[int64]bool{}
	entries := make([]dayEntry, 0, len(activityDays))
	var last dayEntry
	for _, d := range activityDays {
		i := dayIdx(d)
		if seen[i] {
			// Keep the latest timestamp for that day (grace uses raw time).
			if d.After(last.t) {
				last.t = d
			}
			continue
		}
		seen[i] = true
		e := dayEntry{idx: i, t: d}
		entries = append(entries, e)
		if last.t.IsZero() || d.After(last.t) {
			last = e
		}
	}
	sort.Slice(entries, func(a, b int) bool { return entries[a].idx < entries[b].idx })

	longest := longestRun(entries)

	grace := cfg.GracePeriod
	if grace <= 0 {
		grace = DefaultStreakConfig().GracePeriod
	}
	if now.Sub(last.t) > grace {
		return StreakState{Current: 0, Longest: longest, Broken: true}
	}
	current := currentRun(entries)
	return StreakState{Current: current, Longest: longest, Broken: false}
}

// currentRun counts consecutive calendar-day steps backward from the latest day.
func currentRun(entries []dayEntry) int {
	if len(entries) == 0 {
		return 0
	}
	n := 1
	for i := len(entries) - 1; i > 0; i-- {
		if entries[i].idx-entries[i-1].idx == 1 {
			n++
		} else {
			break
		}
	}
	return n
}

// longestRun returns the maximum run of consecutive calendar-day steps.
func longestRun(entries []dayEntry) int {
	if len(entries) == 0 {
		return 0
	}
	best, run := 1, 1
	for i := 1; i < len(entries); i++ {
		if entries[i].idx-entries[i-1].idx == 1 {
			run++
			if run > best {
				best = run
			}
		} else {
			run = 1
		}
	}
	return best
}
