package engagement

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func day(hoursAgo int) time.Time {
	return time.Now().Add(-time.Duration(hoursAgo) * time.Hour)
}

func TestComputeStreak_Empty(t *testing.T) {
	s := ComputeStreak(nil, time.Now(), DefaultStreakConfig())
	assert.Equal(t, 0, s.Current)
	assert.Equal(t, 0, s.Longest)
	assert.False(t, s.Broken)
}

func TestComputeStreak_Consecutive(t *testing.T) {
	now := time.Now()
	days := []time.Time{
		now.Add(-72 * time.Hour),
		now.Add(-48 * time.Hour),
		now.Add(-24 * time.Hour),
		now.Add(-1 * time.Hour),
	}
	s := ComputeStreak(days, now, DefaultStreakConfig())
	assert.Equal(t, 4, s.Current)
	assert.Equal(t, 4, s.Longest)
	assert.False(t, s.Broken)
}

func TestComputeStreak_WithinGraceAlive(t *testing.T) {
	now := time.Now()
	// Last activity 30h ago; 36h grace tolerates one missed day.
	days := []time.Time{now.Add(-30 * time.Hour)}
	s := ComputeStreak(days, now, DefaultStreakConfig())
	assert.False(t, s.Broken, "30h gap within 36h grace must keep streak alive")
}

func TestComputeStreak_BeyondGraceBroken(t *testing.T) {
	now := time.Now()
	// Last activity 48h ago; exceeds 36h grace.
	days := []time.Time{now.Add(-48 * time.Hour)}
	s := ComputeStreak(days, now, DefaultStreakConfig())
	assert.True(t, s.Broken, "48h gap beyond 36h grace must break streak")
	assert.Equal(t, 0, s.Current)
}

// Mutation target: if the `>` in the grace check were `>=`, a gap exactly
// equal to the grace would flip from alive to broken.
func TestComputeStreak_GraceBoundaryExclusive(t *testing.T) {
	now := time.Now()
	exact := now.Add(-36 * time.Hour) // exactly the grace duration
	s := ComputeStreak([]time.Time{exact}, now, DefaultStreakConfig())
	assert.False(t, s.Broken, "gap exactly == grace must NOT break (exclusive >)")
}

func TestEffectiveGrace_IncludesFreezes(t *testing.T) {
	cfg := DefaultStreakConfig()
	g0 := EffectiveGrace(cfg, 0)
	g2 := EffectiveGrace(cfg, 2)
	assert.Equal(t, 36*time.Hour, g0)
	assert.Equal(t, 36*time.Hour+48*time.Hour, g2)
}

func TestComputeStreak_FreezeExtendsGrace(t *testing.T) {
	now := time.Now()
	days := []time.Time{now.Add(-60 * time.Hour)} // 60h gap, beyond base 36h
	// Without freeze: broken.
	base := ComputeStreak(days, now, DefaultStreakConfig())
	assert.True(t, base.Broken)
	// With 2 freezes (grace -> 84h): alive.
	ext := ComputeStreak(days, now, StreakConfig{GracePeriod: EffectiveGrace(DefaultStreakConfig(), 2)})
	assert.False(t, ext.Broken)
}

func TestComputeStreak_LongestIndependentOfCurrent(t *testing.T) {
	now := time.Now()
	// Past run of 5, then a gap, then current run of 2.
	days := []time.Time{
		now.Add(-240 * time.Hour),
		now.Add(-216 * time.Hour),
		now.Add(-192 * time.Hour),
		now.Add(-168 * time.Hour),
		now.Add(-144 * time.Hour),
		now.Add(-48 * time.Hour),
		now.Add(-24 * time.Hour),
	}
	s := ComputeStreak(days, now, DefaultStreakConfig())
	require.Equal(t, 5, s.Longest)
	require.Equal(t, 2, s.Current)
	assert.False(t, s.Broken)
}
