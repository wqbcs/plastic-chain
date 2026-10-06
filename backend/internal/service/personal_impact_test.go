package service

import (
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// F5 personal-impact panel service wiring: GetPersonalImpact aggregates the
// user's carbon account + the operator equivalence table and hands it to the
// pure layer. Nil-safety: a fresh user with no verified recycling still gets
// a valid, honest (zero) panel — the my-impact page must never hard-fail.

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
