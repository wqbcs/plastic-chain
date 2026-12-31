package engagement

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestEvaluateXPCap_UnderCap(t *testing.T) {
	now := noon()
	events := []XPEvent{
		{Action: "sort", At: now.Add(-2 * time.Hour), XP: 50},
	}
	granted, remaining := EvaluateXPCap(30, events, now, DefaultAntiCheatConfig())
	assert.Equal(t, 30, granted)
	assert.Equal(t, 200-50-30, remaining)
}

func TestEvaluateXPCap_OverCapCapped(t *testing.T) {
	now := noon()
	events := []XPEvent{
		{Action: "sort", At: now.Add(-2 * time.Hour), XP: 150},
	}
	granted, remaining := EvaluateXPCap(100, events, now, DefaultAntiCheatConfig())
	assert.Equal(t, 50, granted, "cap 200 - spent 150 = 50 remaining")
	assert.Equal(t, 0, remaining)
}

func TestEvaluateXPCap_ZeroRemaining(t *testing.T) {
	now := noon()
	events := []XPEvent{
		{Action: "sort", At: now.Add(-2 * time.Hour), XP: 200},
	}
	granted, remaining := EvaluateXPCap(10, events, now, DefaultAntiCheatConfig())
	assert.Equal(t, 0, granted)
	assert.Equal(t, 0, remaining)
}

// noon returns a fixed midday timestamp for today so relative offsets never
// straddle a local midnight boundary (otherwise an -2h event before 02:00 would
// land on the previous calendar day and break the same-day assumption).
func noon() time.Time {
	n := time.Now()
	return time.Date(n.Year(), n.Month(), n.Day(), 12, 0, 0, 0, n.Location())
}

func TestEvaluateXPCap_OnlySameDayCounts(t *testing.T) {
	now := time.Now()
	events := []XPEvent{
		{Action: "sort", At: now.Add(-48 * time.Hour), XP: 150}, // yesterday, ignored
	}
	granted, _ := EvaluateXPCap(30, events, now, DefaultAntiCheatConfig())
	assert.Equal(t, 30, granted, "yesterday's XP must not count toward today's cap")
}

func TestWithinCooldown_Within(t *testing.T) {
	now := time.Now()
	events := []XPEvent{{Action: "sort", At: now.Add(-1 * time.Minute), XP: 10}}
	assert.True(t, WithinCooldown("sort", events, now, DefaultAntiCheatConfig()))
}

func TestWithinCooldown_Beyond(t *testing.T) {
	now := time.Now()
	events := []XPEvent{{Action: "sort", At: now.Add(-5 * time.Minute), XP: 10}}
	assert.False(t, WithinCooldown("sort", events, now, DefaultAntiCheatConfig()))
}

// Mutation target: cooldown boundary. If `<` were `<=`, an event exactly
// cooldown ago would wrongly be flagged within cooldown.
func TestWithinCooldown_BoundaryExclusive(t *testing.T) {
	now := time.Now()
	events := []XPEvent{{Action: "sort", At: now.Add(-2 * time.Minute), XP: 10}} // exactly cooldown
	assert.False(t, WithinCooldown("sort", events, now, DefaultAntiCheatConfig()))
}

func TestWithinCooldown_DifferentActionIgnored(t *testing.T) {
	now := time.Now()
	events := []XPEvent{{Action: "other", At: now.Add(-1 * time.Minute), XP: 10}}
	assert.False(t, WithinCooldown("sort", events, now, DefaultAntiCheatConfig()))
}

func TestWithinCooldown_NoHistory(t *testing.T) {
	assert.False(t, WithinCooldown("sort", nil, time.Now(), DefaultAntiCheatConfig()))
}
