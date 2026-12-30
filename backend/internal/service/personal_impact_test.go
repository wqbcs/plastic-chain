package service

import (
	"testing"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// F5 personal-impact panel service wiring: GetPersonalImpact aggregates the
// user's carbon account + the operator equivalence table and hands it to the
// pure layer. Nil-safety: a fresh user with no verified recycling still gets
// a valid, honest (zero) panel — the my-impact page must never hard-fail.

// TestGetPersonalImpact_RepoErrorPropagates pins the panel failure contract: a
// real DB error on the carbon-account lookup must surface (not degrade to a
// zero-but-valid panel), returning nil view + error.
func TestGetPersonalImpact_RepoErrorPropagates(t *testing.T) {
	db := setupTestDB(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())
	svc := newF2RecyclingService(t, db)

	view, err := svc.GetPersonalImpact(1)
	require.Error(t, err, "expected carbon account lookup error to propagate")
	require.Nil(t, view)
}

func TestGetPersonalImpact_FreshUser_ZeroButValid(t *testing.T) {
	db := setupTestDB(t)
	svc := newF2RecyclingService(t, db)

	// Seed a user.
	u := &model.User{OpenID: "f5-fresh", Nickname: "F5", InviteCode: "F5U", Status: "ACTIVE"}
	require.NoError(t, db.Create(u).Error)

	view, err := svc.GetPersonalImpact(u.ID)
	require.NoError(t, err)
	require.NotNil(t, view)
	// No verified recycling yet: every number is zero but the panel is valid.
	assert.Equal(t, 0.0, view.CarbonReductionKg)
	assert.Equal(t, 0, view.CyclesCompleted)
	// The reference table (if any seeded rows) is forwarded as anchors; empty
	// here because no operator equivalences are seeded in the base fixture.
	assert.Empty(t, view.Equivalences)
	assert.Equal(t, "impact.share.personal", view.ShareTagline.MessageKey)
}

func TestGetPersonalImpact_WithVerifiedCarbon(t *testing.T) {
	db := setupTestDB(t)
	svc := newF2RecyclingService(t, db)
	carbonRepo := repository.NewCarbonRepository(db)

	u := &model.User{OpenID: "f5-active", Nickname: "F5A", InviteCode: "F5A", Status: "ACTIVE"}
	require.NoError(t, db.Create(u).Error)

	// A verified recycling order lands a real carbon reduction on the account.
	// Use the service's real credit path so the account is non-trivial.
	_ = carbonRepo // direct seed below is simpler and deterministic
	require.NoError(t, db.Create(&model.CarbonAccount{
		UserID:                 u.ID,
		TotalRecycledKg:        20,
		TotalCarbonReductionKg: 12.4,
		CyclesCompleted:        6,
		BadgeLevel:             "SILVER",
	}).Error)

	// Seed an operator equivalence row (tree) so the relatable anchor renders.
	require.NoError(t, db.Create(&model.CarbonEquivalence{
		Name:       "树木固碳",
		Unit:       "棵",
		Factor:     18.9,
		SourceName: "GreenLife",
		SourceURL:  "https://example.com/tree",
		Version:    "1",
	}).Error)

	view, err := svc.GetPersonalImpact(u.ID)
	require.NoError(t, err)
	require.NotNil(t, view)

	// The account numbers carry straight through (anti-greenwashing: real data).
	assert.Equal(t, 12.4, view.CarbonReductionKg)
	assert.Equal(t, 20.0, view.TotalRecycledKg)
	assert.Equal(t, 6, view.CyclesCompleted)
	assert.Equal(t, "SILVER", view.BadgeLevel)

	// The tree anchor: 12.4 / 18.9 ≈ 0.656 -> 0.7 (1dp).
	require.Len(t, view.Equivalences, 1)
	assert.Equal(t, "树木固碳", view.Equivalences[0].Name)
	assert.InDelta(t, 12.4/18.9, view.Equivalences[0].Amount, 1e-9)
	assert.Equal(t, "https://example.com/tree", view.Equivalences[0].SourceURL)
	// The relatable share-tree line.
	assert.InDelta(t, 0.7, view.ShareTagline.TreesPlanted, 0.05)
}

// TestGetPersonalImpact_StreakInjected guards the F5 深化 wiring: GetPersonalImpact
// must feed the user's real activity days into the pure streak decision layer, so
// the panel's "连续天数" number is NOT the constant 0 the field used to be. This is
// the mutation-capture test: if the service ever regresses to omitting
// PersonalImpactInput.StreakDays, StreakDays reads 0 and this assertion fails.
func TestGetPersonalImpact_StreakInjected(t *testing.T) {
	db := setupTestDB(t)
	svc := newF2RecyclingService(t, db)
	recyclingRepo := repository.NewRecyclingOrderRepository(db)

	u := &model.User{OpenID: "f5-streak", Nickname: "F5S", InviteCode: "F5S", Status: "ACTIVE"}
	require.NoError(t, db.Create(u).Error)

	// Seed a carbon account so the panel is non-empty (independent of streak).
	require.NoError(t, db.Create(&model.CarbonAccount{
		UserID:                 u.ID,
		TotalRecycledKg:        30,
		TotalCarbonReductionKg: 18,
		CyclesCompleted:        3,
		BadgeLevel:             "GOLD",
	}).Error)

	// Three consecutive days of verified activity (today + yesterday + day-before)
	// => a current streak of 3 days under the default 36h grace.
	now := time.Now()
	days := []time.Time{
		now.AddDate(0, 0, -2),
		now.AddDate(0, 0, -1),
		now,
	}
	for _, d := range days {
		// Minimal valid order (RecoveryPointID 0 is the accepted test fixture
		// convention; see recycling_repository_test.go). The created_at is forced
		// to the intended activity day so the three rows form a 3-day run
		// (AutoCreateTime would otherwise stamp "now" for all, collapsing it to 1).
		require.NoError(t, db.Create(&model.RecyclingOrder{
			UserId:          u.ID,
			RecoveryPointID: 0,
			MaterialType:    "PET",
			WeightKg:        1.0,
			Status:          "VERIFIED",
		}).Error)
		// Find the just-inserted row and stamp its created_at to the activity day.
		var last model.RecyclingOrder
		require.NoError(t, db.Order("id desc").Where("user_id = ?", u.ID).First(&last).Error)
		require.NoError(t, db.Model(&last).Update("created_at", d).Error)
	}

	// Sanity: the reused repo method returns the three activity days.
	rows, err := recyclingRepo.ActivityByUsers([]uint64{u.ID}, now.AddDate(0, 0, -60), now)
	require.NoError(t, err)
	require.Len(t, rows, 3)

	view, err := svc.GetPersonalImpact(u.ID)
	require.NoError(t, err)
	require.NotNil(t, view)

	// The streak is real, not the constant 0 the field used to be: three
	// consecutive active days end today => Current=3.
	assert.Equal(t, 3, view.StreakDays, "F5 must inject the user's real streak, not a hard-coded 0")
	// The other panel numbers still carry through (streak wiring did not disturb them).
	assert.Equal(t, 18.0, view.CarbonReductionKg)
	assert.Equal(t, 3, view.CyclesCompleted)
}

// TestGetPersonalImpact_StreakBrokenIsZero guards the fail-honest side: when the
// user's last activity falls beyond the effective grace window, ComputeStreak
// reports a broken streak => 0. This proves the wiring surfaces the REAL state
// (a broken streak honestly zeroes) rather than a stale positive.
func TestGetPersonalImpact_StreakBrokenIsZero(t *testing.T) {
	db := setupTestDB(t)
	svc := newF2RecyclingService(t, db)

	u := &model.User{OpenID: "f5-streakbroken", Nickname: "F5SB", InviteCode: "F5SB", Status: "ACTIVE"}
	require.NoError(t, db.Create(u).Error)

	// A single activity 20 days ago: far outside the 36h grace + 2 freezes (max
	// ~3.5d effective), so the streak is broken => Current 0.
	require.NoError(t, db.Create(&model.RecyclingOrder{
		UserId:          u.ID,
		RecoveryPointID: 0,
		MaterialType:    "PET",
		WeightKg:        1.0,
		Status:          "VERIFIED",
	}).Error)
	// Stamp the order's created_at back to 20 days ago (a lapsed run).
	old := time.Now().AddDate(0, 0, -20)
	require.NoError(t, db.Model(&model.RecyclingOrder{}).Where("user_id = ?", u.ID).Update("created_at", old).Error)

	view, err := svc.GetPersonalImpact(u.ID)
	require.NoError(t, err)
	require.NotNil(t, view)
	// Broken streak => honest zero, not a stale positive number.
	assert.Equal(t, 0, view.StreakDays)
}
