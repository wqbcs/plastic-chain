package engagement

import (
	"math"
	"testing"
	"time"
)

func goalWindow() (time.Time, time.Time) {
	return time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)
}

func validRecycledGoal() TeamGoalSpec {
	s, e := goalWindow()
	return TeamGoalSpec{
		ID:      "G-1",
		Title:   "October kg push",
		Metric:  MetricRecycledKg,
		StartAt: s,
		EndAt:   e,
		Tiers: []GoalTier{
			{Name: "BRONZE", Threshold: 100},
			{Name: "SILVER", Threshold: 250},
			{Name: "GOLD", Threshold: 500},
		},
	}
}

// Cumulative team challenge: value is the SUM across members (Cohorty's
// "each member's contribution counts equally, whether small or large").
func TestEvaluateTeamGoal_RecycledKgSum(t *testing.T) {
	spec := validRecycledGoal()
	members := []MemberContribution{
		{MemberUserID: 1, Value: 30},
		{MemberUserID: 2, Value: 50},
		{MemberUserID: 3, Value: 0},   // dormant: contributes 0, not counted as participating
		{MemberUserID: 4, Value: 40},
		{MemberUserID: 4, Value: 15},  // duplicate row for same user collapses: breadth stays 3, sum still adds
	}
	got := EvaluateTeamGoal(spec, members, map[string]bool{})
	if got.Value != 135 {
		t.Fatalf("expected team value 135, got %f", got.Value)
	}
	// 135 >= 100 (BRONZE) but < 250 (SILVER) => tier BRONZE, pct = 135/250 = 54.
	if got.TierName != "BRONZE" {
		t.Fatalf("expected tier BRONZE, got %q", got.TierName)
	}
	if math.Abs(got.Pct-54.0) > 0.001 {
		t.Fatalf("expected pct 54, got %f", got.Pct)
	}
	// Breadth: distinct users with value>0 = {1,2,4} = 3 (dormant 3 excluded,
	// duplicate 4 counted once).
	if got.MembersContributed != 3 {
		t.Fatalf("expected 3 distinct contributing members, got %d", got.MembersContributed)
	}
	if got.TotalMembers != 5 {
		t.Fatalf("expected 5 total member rows, got %d", got.TotalMembers)
	}
	// First crossing of BRONZE (not in alreadyUnlocked) => milestone fires.
	if got.MilestoneUnlocked != "BRONZE" {
		t.Fatalf("expected milestone BRONZE unlock, got %q", got.MilestoneUnlocked)
	}
}

// A team that has already unlocked a tier does NOT re-fire that milestone.
func TestEvaluateTeamGoal_MilestoneDoesNotRefire(t *testing.T) {
	spec := validRecycledGoal()
	members := []MemberContribution{{MemberUserID: 1, Value: 100}}
	got := EvaluateTeamGoal(spec, members, map[string]bool{"BRONZE": true})
	if got.TierName != "BRONZE" {
		t.Fatalf("expected tier BRONZE, got %q", got.TierName)
	}
	if got.MilestoneUnlocked != "" {
		t.Fatalf("BRONZE already unlocked: milestone must not re-fire, got %q", got.MilestoneUnlocked)
	}
}

// Past the top tier: pct clamps to 100 (full bar), tier is the top name.
func TestEvaluateTeamGoal_PastTopTierPctClamps(t *testing.T) {
	spec := validRecycledGoal()
	members := []MemberContribution{{MemberUserID: 1, Value: 99999}}
	got := EvaluateTeamGoal(spec, members, map[string]bool{})
	if got.TierName != "GOLD" {
		t.Fatalf("expected tier GOLD, got %q", got.TierName)
	}
	if got.Pct != 100 {
		t.Fatalf("past the top tier, pct must clamp to 100, got %f", got.Pct)
	}
}

// Below the first tier: no tier, but a partial progress bar (value / first
// threshold) so the team still sees forward momentum.
func TestEvaluateTeamGoal_BelowFirstTier(t *testing.T) {
	spec := validRecycledGoal()
	members := []MemberContribution{{MemberUserID: 1, Value: 50}}
	got := EvaluateTeamGoal(spec, members, map[string]bool{})
	if got.TierName != "" {
		t.Fatalf("below the first tier must have no tier, got %q", got.TierName)
	}
	// 50 / 100 (first tier threshold) = 50pct.
	if math.Abs(got.Pct-50.0) > 0.001 {
		t.Fatalf("expected pct 50, got %f", got.Pct)
	}
	if got.MilestoneUnlocked != "" {
		t.Fatalf("no tier cleared, no milestone, got %q", got.MilestoneUnlocked)
	}
}

// Participation metric: value = (#active distinct users / total rows) * 100.
// A duplicated member row must NOT double the active count.
func TestEvaluateTeamGoal_ParticipationPct(t *testing.T) {
	s, e := goalWindow()
	spec := TeamGoalSpec{
		ID: "G-2", Title: "Show up", Metric: MetricParticipationPct,
		StartAt: s, EndAt: e,
		Tiers: []GoalTier{{Name: "ACTIVE", Threshold: 60}},
	}
	// 4 distinct users; 2 of them acted (value>0), user 2 appears twice (both
	// rows are positive but breadth counts once).
	members := []MemberContribution{
		{MemberUserID: 1, Value: 1},
		{MemberUserID: 2, Value: 1},
		{MemberUserID: 2, Value: 1},
		{MemberUserID: 3, Value: 0},
		{MemberUserID: 4, Value: 0},
	}
	got := EvaluateTeamGoal(spec, members, map[string]bool{})
	// distinct active = {1,2} = 2; total rows = 5; 2/5*100 = 40.
	if math.Abs(got.Value-40.0) > 0.001 {
		t.Fatalf("expected participation 40pct, got %f", got.Value)
	}
	if got.MembersContributed != 2 {
		t.Fatalf("expected 2 distinct active members, got %d", got.MembersContributed)
	}
	// 40 < 60 => no tier.
	if got.TierName != "" {
		t.Fatalf("40pct is below the 60 threshold, expected no tier, got %q", got.TierName)
	}
}

// An empty member set is a misconfiguration, not an error: it returns a
// zero progress (the team page must never hard-fail). Strict guard.
func TestEvaluateTeamGoal_EmptyMembersIsZeroNotError(t *testing.T) {
	spec := validRecycledGoal()
	got := EvaluateTeamGoal(spec, nil, map[string]bool{})
	if got.Value != 0 || got.TierName != "" || got.MembersContributed != 0 || got.TotalMembers != 0 {
		t.Fatalf("empty member set must yield zero progress, got %+v", got)
	}
	if got.MilestoneUnlocked != "" {
		t.Fatalf("no members => no milestone, got %q", got.MilestoneUnlocked)
	}
}

// NewTeamGoal rejects the invalid specs that would otherwise produce silent
// garbage progress (fail-closed guard branches).
func TestNewTeamGoal_RejectsInvalidSpecs(t *testing.T) {
	s, e := goalWindow()
	base := TeamGoalSpec{ID: "X", Title: "x", StartAt: s, EndAt: e}

	// Unknown metric.
	badMetric := base
	badMetric.Metric = GoalMetric("WEIRD")
	if _, err := NewTeamGoal(badMetric); err == nil {
		t.Fatal("unknown metric must be rejected")
	}

	// No tiers.
	noTiers := base
	noTiers.Metric = MetricRecycledKg
	if _, err := NewTeamGoal(noTiers); err == nil {
		t.Fatal("empty tier set must be rejected")
	}

	// Non-increasing tiers.
	badTiers := base
	badTiers.Metric = MetricRecycledKg
	badTiers.Tiers = []GoalTier{{Name: "A", Threshold: 100}, {Name: "B", Threshold: 100}}
	if _, err := NewTeamGoal(badTiers); err == nil {
		t.Fatal("non-increasing tiers must be rejected")
	}

	// EndAt not after StartAt.
	badWindow := base
	badWindow.Metric = MetricRecycledKg
	badWindow.Tiers = []GoalTier{{Name: "A", Threshold: 1}}
	badWindow.EndAt = s // == StartAt
	if _, err := NewTeamGoal(badWindow); err == nil {
		t.Fatal("EndAt must be strictly after StartAt")
	}

	// A valid spec passes.
	good := base
	good.Metric = MetricRecycledKg
	good.Tiers = []GoalTier{{Name: "A", Threshold: 1}, {Name: "B", Threshold: 5}}
	if _, err := NewTeamGoal(good); err != nil {
		t.Fatalf("valid spec must pass, got %v", err)
	}
}
