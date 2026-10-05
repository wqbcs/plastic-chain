package engagement

import "time"

// AntiCheatConfig holds the rules that prevent "gaming the system" — brute
// daily XP farming that, in recycling, raises contamination (users chase points
// instead of correct sorting; Sustainability-Directory "dark side of
// gamification"). Mirrors GameifyKit's MaxDailyXp + Cooldown. Pure and
// side-effect free.
type AntiCheatConfig struct {
	// MaxDailyXP caps total XP a user may earn in a UTC day. 0 means uncapped
	// (callers should set a real cap; the default is not zero).
	MaxDailyXP int
	// Cooldown is the minimum gap between two rewards for the SAME action,
	// defeating rapid re-submission of identical events.
	Cooldown time.Duration
}

// DefaultAntiCheatConfig returns the safe defaults (cap + 2-minute action cooldown).
func DefaultAntiCheatConfig() AntiCheatConfig {
	return AntiCheatConfig{MaxDailyXP: 200, Cooldown: 2 * time.Minute}
}

// XPEvent is one reward-earning action occurrence.
type XPEvent struct {
	Action string
	At     time.Time
	XP     int
}

// EvaluateXPCap computes how much of a requested XP grant may actually be awarded
// given the day's already-earned XP. It returns (granted, remaining): granted is
// min(requested, remaining) so the daily cap is never exceeded. Pure.
func EvaluateXPCap(requested int, events []XPEvent, day time.Time, cfg AntiCheatConfig) (granted int, remaining int) {
	if cfg.MaxDailyXP <= 0 {
		cfg.MaxDailyXP = DefaultAntiCheatConfig().MaxDailyXP
	}
	spent := 0
	for _, e := range events {
		if sameDay(e.At, day) {
			spent += e.XP
		}
	}
	remaining = cfg.MaxDailyXP - spent
	if remaining < 0 {
		remaining = 0
	}
	granted = requested
	if granted > remaining {
		granted = remaining
	}
	// Reflect the grant in the remaining budget so callers see post-award state.
	remaining = cfg.MaxDailyXP - spent - granted
	if remaining < 0 {
		remaining = 0
	}
	return granted, remaining
}

// WithinCooldown reports whether awarding `action` at `at` would violate the
// per-action cooldown, given the user's prior events. It inspects only events of
// the same action and returns true when the most recent such event is closer
// than cfg.Cooldown. Pure.
func WithinCooldown(action string, events []XPEvent, at time.Time, cfg AntiCheatConfig) bool {
	if cfg.Cooldown <= 0 {
		return false
	}
	var latest time.Time
	found := false
	for _, e := range events {
		if e.Action != action {
			continue
		}
		if !found || e.At.After(latest) {
			latest = e.At
			found = true
		}
	}
	if !found {
		return false
	}
	return at.Sub(latest) < cfg.Cooldown
}

func sameDay(a, b time.Time) bool {
	return truncateDay(a).Unix() == truncateDay(b).Unix()
}
