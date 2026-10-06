package service

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/plastic-chain/backend/internal/domain/engagement"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestGetTeamGoalView_NilSafe verifies that an unconfigured team goal returns
// Configured=false with nil progress (the team page must never hard-fail).
func TestGetTeamGoalView_NilSafe(t *testing.T) {
	db, svc := newTeamServiceDB(t)
	_ = db

	team := &model.Team{Name: "NoGoalTeam", Type: "FREE", Status: "ACTIVE", InviteCode: "NG-TINV"}
	require.NoError(t, db.Create(team).Error)

	view, err := svc.GetTeamGoalView(team.ID)
	require.NoError(t, err)
	assert.False(t, view.Configured, "no operator goal -> Configured=false")
	assert.Nil(t, view.Progress, "nil progress when unconfigured")
}

// TestGetTeamGoalView_RecycledKg verifies the configured path: a RecycledKg goal
// aggregates the team's verified recycling and the pure layer decides the tier.
func TestGetTeamGoalView_RecycledKg(t *testing.T) {
	db, svc := newTeamServiceDB(t)

	team := &model.Team{Name: "GoalTeam", Type: "FREE", Status: "ACTIVE", InviteCode: "G1-TINV"}
	require.NoError(t, db.Create(team).Error)

	// Two active members with verified recycles, one dormant.
	alice := &model.User{OpenID: "goal-alice", Nickname: "Alice", InviteCode: "G1A", Status: "ACTIVE"}
	bob := &model.User{OpenID: "goal-bob", Nickname: "Bob", InviteCode: "G1B", Status: "ACTIVE"}
	zed := &model.User{OpenID: "goal-zed", Nickname: "Zed", InviteCode: "G1Z", Status: "ACTIVE"}
	require.NoError(t, db.Create(alice).Error)
	require.NoError(t, db.Create(bob).Error)
	require.NoError(t, db.Create(zed).Error)
	require.NoError(t, db.Create(&model.TeamMember{TeamID: team.ID, UserID: alice.ID, Role: "captain"}).Error)
	require.NoError(t, db.Create(&model.TeamMember{TeamID: team.ID, UserID: bob.ID, Role: "member"}).Error)
	require.NoError(t, db.Create(&model.TeamMember{TeamID: team.ID, UserID: zed.ID, Role: "member"}).Error)

	// Verified recycling orders in the goal window.
	start := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2024, 6, 30, 23, 59, 59, 0, time.UTC)
	now := time.Date(2024, 5, 1, 12, 0, 0, 0, time.UTC)
	verifiedAt := time.Date(2024, 4, 10, 0, 0, 0, 0, time.UTC)
	order := func(uid uint64, kg float64) *model.RecyclingOrder {
		return &model.RecyclingOrder{
			UserId:           uid,
			RecoveryPointID:  1,
			MaterialType:     "PLASTIC",
			WeightKg:         kg,
			Status:           "VERIFIED",
			VerifyCode:       "G1",
			VerifiedAt:       &verifiedAt,
			CreatedAt:        now,
			UpdatedAt:        now,
			VerifyCodeExpiresAt: time.Date(2024, 4, 20, 0, 0, 0, 0, time.UTC),
		}
	}
	require.NoError(t, db.Create(order(alice.ID, 5)).Error)
	require.NoError(t, db.Create(order(alice.ID, 3)).Error) // alice = 8 kg
	require.NoError(t, db.Create(order(bob.ID, 4)).Error)   // bob   = 4 kg
	// zed: no orders (dormant)

	// Configure the goal spec in SysConfig (two tiers: BRONZE=10, SILVER=20).
	spec := engagement.TeamGoalSpec{
		ID:      "goal-1",
		Title:   "Recycle more together",
		Metric:  engagement.MetricRecycledKg,
		StartAt: start,
		EndAt:   end,
		Tiers:   []engagement.GoalTier{{Name: "BRONZE", Threshold: 10}, {Name: "SILVER", Threshold: 20}},
	}
	b, _ := json.Marshal(spec)
	require.NoError(t, db.Create(&model.SysConfig{
		ConfigKey:   "team:goal",
		ConfigValue: string(b),
		ConfigType:  "JSON",
	}).Error)

	view, err := svc.GetTeamGoalView(team.ID)
	require.NoError(t, err)
	require.True(t, view.Configured, "goal is configured")
	require.NotNil(t, view.Progress)

	// Team value = alice(8) + bob(4) + zed(0) = 12.
	assert.Equal(t, 12.0, view.Progress.Value)
	// 12 >= BRONZE(10), < SILVER(20) -> tier BRONZE, denominator = SILVER(20).
	assert.Equal(t, "BRONZE", view.Progress.TierName)
	assert.InDelta(t, 12.0/20.0*100, view.Progress.Pct, 0.001) // 60%
	// Breadth: distinct members with value > 0 = alice + bob = 2 of 3.
	assert.Equal(t, 2, view.Progress.MembersContributed)
	assert.Equal(t, 3, view.Progress.TotalMembers)
	// First crossing of BRONZE fires the milestone.
	assert.Equal(t, "BRONZE", view.Progress.MilestoneUnlocked)
}

// TestGetTeamGoalView_ParticipationPct verifies the participation-% metric: the
// team scores on the share of members who verified at least one recycle.
func TestGetTeamGoalView_ParticipationPct(t *testing.T) {
	db, svc := newTeamServiceDB(t)

	team := &model.Team{Name: "PartTeam", Type: "FREE", Status: "ACTIVE", InviteCode: "P1-TINV"}
	require.NoError(t, db.Create(team).Error)

	// 4 members; 1 active (verified), 3 dormant.
	users := make([]*model.User, 4)
	for i, oid := range []string{"p-a", "p-b", "p-c", "p-d"} {
		users[i] = &model.User{OpenID: "part-" + oid, Nickname: oid, InviteCode: "P1" + string(rune('A'+i)), Status: "ACTIVE"}
		require.NoError(t, db.Create(users[i]).Error)
		require.NoError(t, db.Create(&model.TeamMember{TeamID: team.ID, UserID: users[i].ID, Role: "member"}).Error)
	}
	verifiedAt := time.Date(2024, 4, 10, 0, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&model.RecyclingOrder{
		UserId: users[0].ID, RecoveryPointID: 1, MaterialType: "PLASTIC", WeightKg: 1,
		Status: "VERIFIED", VerifyCode: "P1", VerifiedAt: &verifiedAt,
		CreatedAt: time.Now(), UpdatedAt: time.Now(), VerifyCodeExpiresAt: time.Now(),
	}).Error)

	start := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2024, 6, 30, 23, 59, 59, 0, time.UTC)
	spec := engagement.TeamGoalSpec{
		ID:      "part-goal",
		Title:   "Everyone shows up",
		Metric:  engagement.MetricParticipationPct,
		StartAt: start,
		EndAt:   end,
		Tiers:   []engagement.GoalTier{{Name: "BRONZE", Threshold: 25}, {Name: "SILVER", Threshold: 50}, {Name: "GOLD", Threshold: 75}},
	}
	b, _ := json.Marshal(spec)
	require.NoError(t, db.Create(&model.SysConfig{ConfigKey: "team:goal", ConfigValue: string(b), ConfigType: "JSON"}).Error)

	view, err := svc.GetTeamGoalView(team.ID)
	require.NoError(t, err)
	require.NotNil(t, view.Progress)
	// 1 of 4 active = 25%.
	assert.InDelta(t, 25.0, view.Progress.Value, 0.001)
	// 25 clears BRONZE(25), denominator = SILVER(50) -> 50%.
	assert.Equal(t, "BRONZE", view.Progress.TierName)
	assert.InDelta(t, 50.0, view.Progress.Pct, 0.001)
	assert.Equal(t, 1, view.Progress.MembersContributed)
	assert.Equal(t, 4, view.Progress.TotalMembers)
}

// TestGetTeamGoalView_MilestoneIdempotent verifies the F4 "first crossing"
// invariant is DURABLE across reads: the milestone fires exactly ONCE. The
// first read unlocks BRONZE (and persists the ledger); a second read of the
// same team goal does NOT re-fire the milestone (the team has already won it).
// This is the mutation-critical test — if GetTeamGoalView still passed a nil
// / empty ledger, the second read would re-report "BRONZE" and this test goes
// red.
func TestGetTeamGoalView_MilestoneIdempotent(t *testing.T) {
	db, svc := newTeamServiceDB(t)

	team := &model.Team{Name: "MileTeam", Type: "CLASS", Status: "ACTIVE", InviteCode: "M1-TINV"}
	require.NoError(t, db.Create(team).Error)

	alice := &model.User{OpenID: "mile-alice", Nickname: "Alice", InviteCode: "M1A", Status: "ACTIVE"}
	require.NoError(t, db.Create(alice).Error)
	require.NoError(t, db.Create(&model.TeamMember{TeamID: team.ID, UserID: alice.ID, Role: "captain"}).Error)

	start := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2024, 6, 30, 23, 59, 59, 0, time.UTC)
	now := time.Date(2024, 5, 1, 12, 0, 0, 0, time.UTC)
	verifiedAt := time.Date(2024, 4, 10, 0, 0, 0, 0, time.UTC)
	// alice contributes 12 kg -> clears BRONZE(10).
	require.NoError(t, db.Create(&model.RecyclingOrder{
		UserId: alice.ID, RecoveryPointID: 1, MaterialType: "PLASTIC", WeightKg: 12,
		Status: "VERIFIED", VerifyCode: "M1", VerifiedAt: &verifiedAt,
		CreatedAt: now, UpdatedAt: now, VerifyCodeExpiresAt: time.Date(2024, 4, 20, 0, 0, 0, 0, time.UTC),
	}).Error)

	spec := engagement.TeamGoalSpec{
		ID:      "goal-mile",
		Title:   "Milestone team",
		Metric:  engagement.MetricRecycledKg,
		StartAt: start,
		EndAt:   end,
		Tiers:   []engagement.GoalTier{{Name: "BRONZE", Threshold: 10}, {Name: "SILVER", Threshold: 30}},
	}
	b, _ := json.Marshal(spec)
	require.NoError(t, db.Create(&model.SysConfig{ConfigKey: "team:goal", ConfigValue: string(b), ConfigType: "JSON"}).Error)

	// First read: BRONZE is newly cleared -> milestone fires, ledger persists.
	first, err := svc.GetTeamGoalView(team.ID)
	require.NoError(t, err)
	require.True(t, first.Configured)
	assert.Equal(t, "BRONZE", first.Progress.TierName)
	assert.Equal(t, "BRONZE", first.Progress.MilestoneUnlocked, "first crossing fires the milestone")

	// Second read (same goal, same contributions): the tier is already in the
	// ledger, so the milestone must NOT re-fire.
	second, err := svc.GetTeamGoalView(team.ID)
	require.NoError(t, err)
	assert.Equal(t, "BRONZE", second.Progress.TierName, "tier still BRONZE (no new crossing)")
	assert.Empty(t, second.Progress.MilestoneUnlocked, "milestone must NOT re-fire on the second read")

	// The ledger is durably recorded for this goal id.
	var rec model.TeamGoalRecord
	require.NoError(t, db.Where("goal_id = ?", "goal-mile").First(&rec).Error)
	tiers, uerr := rec.UnlockedTiers()
	require.NoError(t, uerr)
	assert.Equal(t, []string{"BRONZE"}, tiers, "ledger recorded exactly the newly-cleared tier")
}

// TestGetTeamGoalView_BelowFirstTier verifies the "fill forward" rule: a value
// below the first tier threshold uses that threshold as the progress
// denominator (the bar fills toward 100% of the way to tier 1, not +inf).
func TestGetTeamGoalView_BelowFirstTier(t *testing.T) {
	db, svc := newTeamServiceDB(t)

	team := &model.Team{Name: "BelowTeam", Type: "FREE", Status: "ACTIVE", InviteCode: "B1-TINV"}
	require.NoError(t, db.Create(team).Error)
	u := &model.User{OpenID: "below-u", Nickname: "B", InviteCode: "B1U", Status: "ACTIVE"}
	require.NoError(t, db.Create(u).Error)
	require.NoError(t, db.Create(&model.TeamMember{TeamID: team.ID, UserID: u.ID, Role: "captain"}).Error)

	verifiedAt := time.Date(2024, 4, 10, 0, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&model.RecyclingOrder{
		UserId: u.ID, RecoveryPointID: 1, MaterialType: "PLASTIC", WeightKg: 5,
		Status: "VERIFIED", VerifyCode: "B1", VerifiedAt: &verifiedAt,
		CreatedAt: time.Now(), UpdatedAt: time.Now(), VerifyCodeExpiresAt: time.Now(),
	}).Error)

	// Tiers start at 10; value 5 is below the first tier.
	start := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2024, 6, 30, 23, 59, 59, 0, time.UTC)
	spec := engagement.TeamGoalSpec{
		ID:      "below",
		Title:   "First tier",
		Metric:  engagement.MetricRecycledKg,
		StartAt: start,
		EndAt:   end,
		Tiers:   []engagement.GoalTier{{Name: "BRONZE", Threshold: 10}},
	}
	b, _ := json.Marshal(spec)
	require.NoError(t, db.Create(&model.SysConfig{ConfigKey: "team:goal", ConfigValue: string(b), ConfigType: "JSON"}).Error)

	view, err := svc.GetTeamGoalView(team.ID)
	require.NoError(t, err)
	require.NotNil(t, view.Progress)
	assert.Equal(t, 5.0, view.Progress.Value)
	assert.Empty(t, view.Progress.TierName, "below first tier -> no tier")
	// Fill-forward: 5 / 10 * 100 = 50% (NOT +inf -> 100).
	assert.InDelta(t, 50.0, view.Progress.Pct, 0.001)
	assert.Empty(t, view.Progress.MilestoneUnlocked)
}
