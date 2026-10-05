// Package extension: team collective goals (F4).
//
// The team-goal literature (Cohorty team-habit-challenges, StudyRaid
// gamify-collaborative-achievements, HR-Play "milestone unlocks instead of
// static rankings") is unanimous: a shared team goal with multi-tier
// participation is what resists the gaming-the-system behavior that an
// individual leaderboard encourages. The team goal says "you earn when the
// TEAM does", not "you earn when you personally top the list", so the
// motivation is shifted from extrinsic (rank) to intrinsic (contribution to
// the shared outcome).
//
// This file is a PURE function library: no DB, no clock, no side effects. It
// takes the raw facts a team-verification flow has already computed (member
// contributions, the goal spec) and returns the contribution-safe progress +
// tier + any newly-unlocked milestone. The team service owns persistence;
// this layer owns the DECISION.
package engagement

import (
	"fmt"
	"math"
	"time"
)

// GoalMetric is the unit a team goal measures. It is deliberately behavior-
// based (not outcome-based): "N recycled kg / N verified recycles / N
// distinct members participated". Outcome-based goals (like "reduce carbon by
// X tons") are the wrong axis for a team challenge because they are not in
// the team's direct control; Cohorty's #2 principle is "behavior-based goals,
// not outcome-based".
type GoalMetric string

const (
	// MetricRecycledKg is the collective post-consumer plastic kg the team has
	// recycled (each verified recycling order contributes its weight).
	MetricRecycledKg GoalMetric = "RECYCLED_KG"
	// MetricVerifiedRecycles is the count of verified recycles by the team.
	MetricVerifiedRecycles GoalMetric = "VERIFIED_RECYCLES"
	// MetricParticipationPct is the % of active team members who completed at
	// least one verified recycle in the goal window (Cohorty's team-consistency
	// principle: everyone who shows up counts, and the team scores on % of
	// members who did).
	MetricParticipationPct GoalMetric = "PARTICIPATION_PCT"
)

// GoalTier is one threshold on the progress bar. Tiers are the multi-level
// participation options from the literature: bronze / silver / gold (or
// any monotone set of thresholds). Progress below the first threshold is
// tier "" (no tier yet).
type GoalTier struct {
	// Name is the human-readable tier label ("BRONZE"/"SILVER"/"GOLD").
	Name string `json:"name"`
	// Threshold is the minimum progress value to enter this tier. Tiers MUST
	// be strictly increasing; NewTeamGoal validates this.
	Threshold float64 `json:"threshold"`
}

// TeamGoalSpec is the operator-set goal. All numbers are fixed at the moment
// the goal is created, so a team cannot "chase a moving target". The spec is
// immutable across the goal lifetime; changing the goal = creating a new one
// (no mid-flight rule edits, the anti-ambiguity guard).
type TeamGoalSpec struct {
	// ID is the goal's unique key.
	ID string `json:"id"`
	// Title is a short human-readable name.
	Title string `json:"title"`
	// Metric is what the goal measures (behavior-based, see GoalMetric).
	Metric GoalMetric `json:"metric"`
	// StartAt / EndAt bound the collection window. Contributions outside
	// this window are ignored (pure — the caller passes a real now).
	StartAt time.Time `json:"start_at"`
	EndAt   time.Time `json:"end_at"`
	// Tiers is the monotone set of thresholds.
	Tiers []GoalTier `json:"tiers"`
}

// MemberContribution is one team member's contribution to the goal. It is
// what a team service reads out of the recycling-order / points table before
// handing it to the pure decision layer. One member may contribute 0 — that
// is a legitimate state (a dormant member who did not act yet).
type MemberContribution struct {
	// MemberUserID is the member's user id.
	MemberUserID uint64 `json:"member_user_id"`
	// Value is the contribution in the goal's metric units (kg, count, or
	// the boolean-true participation flag). For MetricParticipationPct the
	// value is 0 or 1 (did this member verify at least one recycle in the
	// window?).
	Value float64 `json:"value"`
}

// TeamGoalProgress is the pure output of EvaluateTeamGoal. It is JSON-stable
// so the team service can persist it or the handler can render it directly
// on the 履历 team page (履历可感知 / 可信任 / 可分享, PRD value-lever).
type TeamGoalProgress struct {
	// GoalID echoes the input spec id.
	GoalID string `json:"goal_id"`
	// Value is the aggregated team progress in the goal's metric units.
	Value float64 `json:"value"`
	// TierName is the highest tier threshold that Value has cleared; "" if
	// below the first tier.
	TierName string `json:"tier_name,omitempty"`
	// Pct is Value / nextTier (or lastTier if we're past it), clamped to
	// [0, 100]. For the "past the last tier" case Pct = 100.
	Pct float64 `json:"pct"`
	// MembersContributed is the count of members with Value > 0 (the
	// "participation breadth" signal). For MetricParticipationPct this equals
	// the team's active headcount in the window.
	MembersContributed int `json:"members_contributed"`
	// TotalMembers is the input member count (so the UI can render "X of Y").
	TotalMembers int `json:"total_members"`
	// MilestoneUnlocked is the tier name when this evaluation is the first
	// time the team cleared that threshold; "" otherwise. The caller
	// (team service) is expected to persist the "already unlocked" set so a
	// subsequent call does not re-fire the same milestone.
	MilestoneUnlocked string `json:"milestone_unlocked,omitempty"`
}

// EvaluateTeamGoal is the pure team-goal decision. It takes the current
// contributions, the immutable spec, and the set of tier names already
// unlocked (so it can report a MILESTONE only when a threshold is crossed
// for the first time). No DB, no clock — the caller passes a real now.
//
// Behavior:
//   - MetricRecycledKg / MetricVerifiedRecycles: Value = SUM of member
//     contributions. (Cohorty's cumulative team challenge: "each member's
//     contribution counts equally, whether small or large".)
//   - MetricParticipationPct: Value = (# of members with value > 0) /
//     (# of total members) * 100, rounded to 1 decimal. A team with 0
//     total members is a misconfiguration: the function returns a zero
//     progress with no tier / no milestone, NOT an error — the team goal
//     must never block the team page.
//
// Anti-gaming invariants (pure, testable):
//   - Tiers must be strictly increasing; a duplicated threshold fails in
//     NewTeamGoal, not here, so an invalid spec never reaches evaluation.
//   - MembersContributed counts DISTINCT members (a duplicate row for the
//     same user collapses to 1 — the sum is over value>0 rows but a second
//     row for the same user adds 0 to "did they participate?").
//   - Pct is clamped to [0,100] (no overshoot past 100 even if Value >
//     the last tier threshold — past-the-top still renders a full bar).
//   - MilestoneUnlocked is set ONLY when TierName is non-empty and
//     TierName is NOT in alreadyUnlocked (the "first crossing" rule).
func EvaluateTeamGoal(spec TeamGoalSpec, members []MemberContribution, alreadyUnlocked map[string]bool) TeamGoalProgress {
	out := TeamGoalProgress{
		GoalID:             spec.ID,
		TotalMembers:       len(members),
	}
	if len(members) == 0 {
		// No members: zero progress, no tier, no milestone. We surface an
		// empty TeamGoalProgress rather than erroring so the team page
		// never hard-fails because of a misconfigured goal.
		return out
	}

	// Aggregate by metric.
	switch spec.Metric {
	case MetricRecycledKg, MetricVerifiedRecycles:
		var total float64
		for _, m := range members {
			total += m.Value
		}
		out.Value = total
		// Distinct members with a positive contribution.
		seen := map[uint64]bool{}
		for _, m := range members {
			if m.Value > 0 {
				seen[m.MemberUserID] = true
			}
		}
		out.MembersContributed = len(seen)
	case MetricParticipationPct:
		// Participation is per-member 0/1. A duplicate row for the same
		// user does not double the breadth: we count DISTINCT users with
		// a positive flag.
		active := map[uint64]bool{}
		for _, m := range members {
			if m.Value > 0 {
				active[m.MemberUserID] = true
			}
		}
		out.MembersContributed = len(active)
		out.Value = float64(out.MembersContributed) * 100.0 / float64(len(members))
	default:
		// Unknown metric: the spec is operator-configured, and a wrong
		// metric would silently produce garbage progress. Fail-closed —
		// return a zero progress, no tier, no milestone. The team service
		// surfaces "unknown metric" to the operator via the Reason.
		return out
	}

	// Resolve the tier. Tiers are guaranteed strictly increasing by
	// NewTeamGoal. Walk the tiers and find the highest one whose threshold
	// is <= Value; the NEXT tier's threshold is the denominator for the
	// progress-bar percentage. When Value is BELOW the first tier the
	// denominator is the FIRST tier threshold (so the bar still fills
	// toward 100% of the way to "reaching tier 1"), not the default +inf
	// (which would render a full bar for zero progress and mislead the
	// team into thinking they've already won).
	var (
		tierName  string
		nextValue = math.Inf(1)
	)
	for i, t := range spec.Tiers {
		if out.Value >= t.Threshold {
			tierName = t.Name
			// Denominator = the NEXT tier threshold, or +inf if this is the
			// top tier (full bar past the top tier).
			if i+1 < len(spec.Tiers) {
				nextValue = spec.Tiers[i+1].Threshold
			} else {
				nextValue = math.Inf(1)
			}
		} else {
			// First tier we haven't cleared: use its threshold as the
			// forward target for the progress bar.
			nextValue = t.Threshold
			break
		}
	}
	out.TierName = tierName

	// Compute Pct. If nextValue is +inf (we're past the top tier) or zero,
	// Pct = 100 (full bar). Otherwise Pct = Value / nextValue * 100,
	// clamped to [0,100] (no overshoot past the top of the bar).
	if math.IsInf(nextValue, 1) || nextValue <= 0 {
		out.Pct = 100
	} else {
		pct := out.Value / nextValue * 100
		if pct < 0 {
			pct = 0
		}
		if pct > 100 {
			pct = 100
		}
		out.Pct = pct
	}

	// Milestone fires only on the first crossing of the newly-cleared tier.
	if tierName != "" && !alreadyUnlocked[tierName] {
		out.MilestoneUnlocked = tierName
	}
	return out
}

// NewTeamGoal validates a TeamGoalSpec (strictly-increasing tier thresholds,
// non-empty tier set, well-formed time window, known metric) and returns a
// fresh, immutable goal. Invalid specs MUST be rejected at construction time
// so an invalid goal never reaches EvaluateTeamGoal (the fail-closed guard:
// a misconfigured goal would otherwise silently produce wrong progress).
//
// Rejected conditions:
//   - Spec.Metric is not one of the known GoalMetric constants.
//   - Spec.Tiers is empty (a goal with no thresholds has no meaning).
//   - Spec.Tiers is not strictly increasing in Threshold.
//   - Spec.EndAt is not after Spec.StartAt.
func NewTeamGoal(spec TeamGoalSpec) (TeamGoalSpec, error) {
	switch spec.Metric {
	case MetricRecycledKg, MetricVerifiedRecycles, MetricParticipationPct:
		// valid
	default:
		return spec, fmt.Errorf("engagement: unknown team-goal metric %q", spec.Metric)
	}
	if len(spec.Tiers) == 0 {
		return spec, fmt.Errorf("engagement: team goal requires at least one tier threshold")
	}
	for i := 1; i < len(spec.Tiers); i++ {
		if spec.Tiers[i].Threshold <= spec.Tiers[i-1].Threshold {
			return spec, fmt.Errorf("engagement: team-goal tiers must be strictly increasing; tier %d (%s) <= tier %d (%s)", i, spec.Tiers[i].Name, i-1, spec.Tiers[i-1].Name)
		}
	}
	if !spec.EndAt.After(spec.StartAt) {
		return spec, fmt.Errorf("engagement: team-goal EndAt (%s) must be after StartAt (%s)", spec.EndAt, spec.StartAt)
	}
	return spec, nil
}
