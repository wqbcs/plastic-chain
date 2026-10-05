package engagement

import "time"

// Archetype is a player psychographic identified by the ACM DECS'25 campus
// recycling study. Targeting the right hook per archetype raised sorting
// accuracy materially; a one-size challenge set decays after the novelty phase.
type Archetype string

const (
	// ArchetypeCompetitor is driven by leaderboards and comparison.
	ArchetypeCompetitor Archetype = "COMPETITOR"
	// ArchetypeCollector is driven by badges and collection progress.
	ArchetypeCollector Archetype = "COLLECTOR"
	// ArchetypeCasual is sporadic and needs reminders/nudges to act.
	ArchetypeCasual Archetype = "CASUAL"
)

// BehaviorSignals are the transparent, auditable inputs to archetype
// classification. No ML — the rule set must be explainable to the user and
// deterministically testable.
type BehaviorSignals struct {
	LeaderboardViews int // how often the user opened rankings
	BadgesEarned     int // collection progress
	ActiveDays       int // distinct active days in the observation window
	RemindersNeeded  int // missed actions that needed a nudge
}

// ClassifyArchetype maps signals to an archetype. Precedence: Casual (low
// activity + high reminder need) → Competitor (leaderboard-dominated) →
// Collector (badge-dominated) → default Collector. The default is Collector
// because badge collection is the least extrinsic-reward-dependent hook, which
// resists the motivation-crowding effect (overjustification).
func ClassifyArchetype(s BehaviorSignals) Archetype {
	if s.ActiveDays <= 2 && s.RemindersNeeded >= 3 {
		return ArchetypeCasual
	}
	if s.LeaderboardViews >= 5 && s.LeaderboardViews > s.BadgesEarned*2 {
		return ArchetypeCompetitor
	}
	if s.BadgesEarned >= 3 && s.BadgesEarned >= s.LeaderboardViews {
		return ArchetypeCollector
	}
	return ArchetypeCollector
}

// ChallengeKind enumerates task types. Rotating kinds is the explicit
// novelty-trap counter: the reward must change, not repeat.
type ChallengeKind string

const (
	KindSort    ChallengeKind = "SORT"    // sort-accuracy mini-task
	KindCollect ChallengeKind = "COLLECT" // collect N items / badges
	KindCompete ChallengeKind = "COMPETE" // team / leaderboard challenge
	KindLearn   ChallengeKind = "LEARN"   // education nudge
)

// archetypePool returns the preferred challenge-kind order per archetype,
// most-preferred first. Competitors want competition, Collectors want
// collection, Casuals want gentle learning before action.
func archetypePool(arc Archetype) []ChallengeKind {
	switch arc {
	case ArchetypeCompetitor:
		return []ChallengeKind{KindCompete, KindCollect, KindSort, KindLearn}
	case ArchetypeCollector:
		return []ChallengeKind{KindCollect, KindSort, KindCompete, KindLearn}
	case ArchetypeCasual:
		return []ChallengeKind{KindLearn, KindSort, KindCollect, KindCompete}
	default:
		return []ChallengeKind{KindSort, KindCollect, KindCompete, KindLearn}
	}
}

// SelectAdaptiveChallenge picks the next challenge kind for a user: it walks the
// archetype's preferred pool and returns the first kind whose last completion
// is older than minGap — so a kind done recently (within the novelty window) is
// skipped in favor of a fresh one. This is the concrete anti-novelty-trap lever.
// If every pool kind is too recent, it falls back to the least-recently-used
// kind overall, still changing the task.
func SelectAdaptiveChallenge(arc Archetype, lastDone map[ChallengeKind]time.Time, now time.Time, minGap time.Duration) ChallengeKind {
	for _, k := range archetypePool(arc) {
		at, ok := lastDone[k]
		if !ok || now.Sub(at) >= minGap {
			return k
		}
	}
	return leastRecentlyUsed(lastDone, now)
}

// leastRecentlyUsed returns the kind whose last completion is oldest (or any
// kind if none recorded). Used only as the fallback when the pool is saturated.
func leastRecentlyUsed(lastDone map[ChallengeKind]time.Time, now time.Time) ChallengeKind {
	var best ChallengeKind
	var bestAt time.Time
	init := false
	for k, at := range lastDone {
		if !init || at.Before(bestAt) {
			best, bestAt, init = k, at, true
		}
	}
	if !init {
		return KindSort
	}
	return best
}
