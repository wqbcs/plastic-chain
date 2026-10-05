package engagement

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestClassifyArchetype_Casual(t *testing.T) {
	arc := ClassifyArchetype(BehaviorSignals{ActiveDays: 1, RemindersNeeded: 4})
	assert.Equal(t, ArchetypeCasual, arc)
}

func TestClassifyArchetype_Competitor(t *testing.T) {
	arc := ClassifyArchetype(BehaviorSignals{LeaderboardViews: 10, BadgesEarned: 2, ActiveDays: 8})
	assert.Equal(t, ArchetypeCompetitor, arc)
}

func TestClassifyArchetype_Collector(t *testing.T) {
	arc := ClassifyArchetype(BehaviorSignals{LeaderboardViews: 1, BadgesEarned: 5, ActiveDays: 8})
	assert.Equal(t, ArchetypeCollector, arc)
}

func TestClassifyArchetype_DefaultCollector(t *testing.T) {
	// Balanced active user with no dominant signal -> default Collector.
	arc := ClassifyArchetype(BehaviorSignals{LeaderboardViews: 2, BadgesEarned: 2, ActiveDays: 6})
	assert.Equal(t, ArchetypeCollector, arc)
}

// Mutation target: the Casual rule. If the LeaderboardViews/Badges precedence
// were wrong, a casual user could be misclassified as Competitor/Collector.
func TestClassifyArchetype_CompetitorBeatsCollectorPrecedence(t *testing.T) {
	// High leaderboard + high badges: Competitor rule fires before Collector.
	arc := ClassifyArchetype(BehaviorSignals{LeaderboardViews: 20, BadgesEarned: 8, ActiveDays: 10})
	assert.Equal(t, ArchetypeCompetitor, arc)
}

func TestSelectAdaptiveChallenge_PreferredWhenFresh(t *testing.T) {
	now := time.Now()
	lastDone := map[ChallengeKind]time.Time{KindCompete: now.Add(-48 * time.Hour)}
	k := SelectAdaptiveChallenge(ArchetypeCompetitor, lastDone, now, 24*time.Hour)
	assert.Equal(t, KindCompete, k, "Competitor's top pool kind, done >24h ago, should be selected")
}

func TestSelectAdaptiveChallenge_RotatesWhenRecent(t *testing.T) {
	now := time.Now()
	// Competitor's top kind (COMPETE) done 1h ago (within 24h minGap) -> rotate
	// to next pool kind (COLLECT).
	lastDone := map[ChallengeKind]time.Time{KindCompete: now.Add(-1 * time.Hour)}
	k := SelectAdaptiveChallenge(ArchetypeCompetitor, lastDone, now, 24*time.Hour)
	assert.Equal(t, KindCollect, k, "recent top kind must rotate to next to counter novelty trap")
}

// Mutation target: minGap boundary. If `>=` were `>`, a kind done exactly minGap
// ago would be skipped instead of selected.
func TestSelectAdaptiveChallenge_MinGapBoundaryExclusive(t *testing.T) {
	now := time.Now()
	lastDone := map[ChallengeKind]time.Time{KindCompete: now.Add(-24 * time.Hour)} // exactly minGap
	k := SelectAdaptiveChallenge(ArchetypeCompetitor, lastDone, now, 24*time.Hour)
	assert.Equal(t, KindCompete, k, "kind done exactly minGap ago must be selectable")
}

func TestSelectAdaptiveChallenge_CasualPrefersLearn(t *testing.T) {
	now := time.Now()
	lastDone := map[ChallengeKind]time.Time{}
	k := SelectAdaptiveChallenge(ArchetypeCasual, lastDone, now, 24*time.Hour)
	assert.Equal(t, KindLearn, k, "Casual should start with gentle LEARN")
}
