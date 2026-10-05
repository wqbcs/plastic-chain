package repository

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupCredentialDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.CredentialEvent{}))
	return db
}

func TestCredentialEvent_CreateAndForOrder(t *testing.T) {
	db := setupCredentialDB(t)
	repo := NewCredentialEventRepository(db)

	// An operator-only verification: a single-witness credential.
	ev := &model.CredentialEvent{
		OrderID:          1,
		UserID:           9,
		Action:           "recycle_verify",
		Decision:         "PENDING_REVIEW",
		ReleasedXP:       0,
		ClaimedMaterial:  "PET",
		ObservedMaterial: "PET",
		Reason:           "single-witness credential; held for review (weight 1.0)",
	}
	require.NoError(t, ev.SetEvidence([]model.CredentialEvidenceRow{
		{Kind: "OPERATOR", OK: true, Weight: 1.0, ObservedMaterial: "PET", Note: "M-end operator scan"},
	}))
	require.NoError(t, repo.Create(ev))
	require.NotZero(t, ev.ID)

	got, err := repo.ForOrder(1)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, "PENDING_REVIEW", got[0].Decision)

	// Evidence round-trips through the JSON column.
	rows, err := got[0].Evidence()
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "OPERATOR", rows[0].Kind)
	require.Equal(t, "PET", rows[0].ObservedMaterial)
}

// TestCredentialEvent_NoEvidenceYieldsEmptySlice guards the "no proof
// captured" degradation path: an event created with nil evidence must still
// render as an empty (not nil) evidence slice so the 履历 reader never crashes.
func TestCredentialEvent_NoEvidenceYieldsEmptySlice(t *testing.T) {
	db := setupCredentialDB(t)
	repo := NewCredentialEventRepository(db)

	ev := &model.CredentialEvent{
		OrderID:        2,
		UserID:         9,
		Action:         "recycle_verify",
		Decision:       "REJECTED",
		ReleasedXP:     0,
		ClaimedMaterial: "PET",
		Reason:         "no corroborating evidence",
	}
	require.NoError(t, ev.SetEvidence(nil))
	require.NoError(t, repo.Create(ev))

	got, err := repo.ForOrder(2)
	require.NoError(t, err)
	require.Len(t, got, 1)
	rows, err := got[0].Evidence()
	require.NoError(t, err)
	require.Empty(t, rows)
}

// TestCredentialEvent_ForUserOrderingNewestFirst guards the 履历 timeline
// ordering: the newest credential for a user comes first (id desc).
func TestCredentialEvent_ForUserOrderingNewestFirst(t *testing.T) {
	db := setupCredentialDB(t)
	repo := NewCredentialEventRepository(db)

	for i, dec := range []string{"VERIFIED", "PENDING_REVIEW"} {
		ev := &model.CredentialEvent{OrderID: uint64(10 + i), UserID: 7, Action: "recycle_verify", Decision: dec}
		require.NoError(t, ev.SetEvidence(nil))
		require.NoError(t, repo.Create(ev))
	}
	got, err := repo.ForUser(7, 0)
	require.NoError(t, err)
	require.Len(t, got, 2)
	// Newest (higher id) first.
	require.Equal(t, "PENDING_REVIEW", got[0].Decision)
	require.Equal(t, "VERIFIED", got[1].Decision)
}
