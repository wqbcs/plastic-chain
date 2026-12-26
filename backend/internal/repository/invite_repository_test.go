package repository

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupInviteDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(&model.InviteRelation{}))
	return db
}

func TestInviteRelation_Create(t *testing.T) {
	db := setupInviteDB(t)
	repo := NewInviteRelationRepository(db)

	rel := &model.InviteRelation{
		InviterID:  1,
		InviteeID:  2,
		Status:     "PENDING",
		RewardPoints: 100,
		InviteCode: "CODE123",
	}
	err := repo.Create(rel)
	require.NoError(t, err)
	require.Greater(t, rel.ID, uint64(0))
	require.False(t, rel.CreatedAt.IsZero())
}

func TestInviteRelation_FindByInvitee_Success(t *testing.T) {
	db := setupInviteDB(t)
	repo := NewInviteRelationRepository(db)

	db.Create(&model.InviteRelation{InviterID: 1, InviteeID: 2, Status: "PENDING"})

	got, err := repo.FindByInvitee(2)
	require.NoError(t, err)
	require.Equal(t, uint64(1), got.InviterID)
	require.Equal(t, uint64(2), got.InviteeID)
}

func TestInviteRelation_FindByInvitee_NotFound(t *testing.T) {
	db := setupInviteDB(t)
	repo := NewInviteRelationRepository(db)

	_, err := repo.FindByInvitee(99999)
	require.Equal(t, errcode.ErrNotFound, err)
}

func TestInviteRelation_CountByInviter(t *testing.T) {
	db := setupInviteDB(t)
	repo := NewInviteRelationRepository(db)

	db.Create(&model.InviteRelation{InviterID: 1, InviteeID: 2, Status: "PENDING"})
	db.Create(&model.InviteRelation{InviterID: 1, InviteeID: 3, Status: "REWARDED", RewardPoints: 100})
	db.Create(&model.InviteRelation{InviterID: 1, InviteeID: 4, Status: "REWARDED", RewardPoints: 200})
	db.Create(&model.InviteRelation{InviterID: 2, InviteeID: 5, Status: "PENDING"})

	total, rewarded, err := repo.CountByInviter(1)
	require.NoError(t, err)
	require.Equal(t, int64(3), total)
	require.Equal(t, int64(2), rewarded)
}

func TestInviteRelation_MarkRewarded(t *testing.T) {
	db := setupInviteDB(t)
	repo := NewInviteRelationRepository(db)

	db.Create(&model.InviteRelation{InviterID: 1, InviteeID: 2, Status: "PENDING"})

	rows, err := repo.MarkRewardedTx(db, 2, 50)
	require.NoError(t, err)
	require.Equal(t, int64(1), rows)

	// Verify status changed
	rel, _ := repo.FindByInvitee(2)
	require.Equal(t, "REWARDED", rel.Status)
	require.Equal(t, 50, rel.RewardPoints)
}

func TestInviteRelation_MarkRewarded_AlreadyRewarded(t *testing.T) {
	db := setupInviteDB(t)
	repo := NewInviteRelationRepository(db)

	db.Create(&model.InviteRelation{InviterID: 1, InviteeID: 2, Status: "REWARDED", RewardPoints: 100})

	// Should be no-op: conditional flip affects zero rows.
	rows, err := repo.MarkRewardedTx(db, 2, 50)
	require.NoError(t, err)
	require.Equal(t, int64(0), rows)

	rel, _ := repo.FindByInvitee(2)
	require.Equal(t, 100, rel.RewardPoints) // Should not change
}

func TestInviteRelation_SumRewardPoints(t *testing.T) {
	db := setupInviteDB(t)
	repo := NewInviteRelationRepository(db)

	db.Create(&model.InviteRelation{InviterID: 1, InviteeID: 2, Status: "REWARDED", RewardPoints: 100})
	db.Create(&model.InviteRelation{InviterID: 1, InviteeID: 3, Status: "REWARDED", RewardPoints: 200})
	db.Create(&model.InviteRelation{InviterID: 1, InviteeID: 4, Status: "PENDING", RewardPoints: 50})

	total, err := repo.SumRewardPoints(1)
	require.NoError(t, err)
	require.Equal(t, 300, total)
}

func TestInviteRelation_SumRewardPoints_Empty(t *testing.T) {
	db := setupInviteDB(t)
	repo := NewInviteRelationRepository(db)

	total, err := repo.SumRewardPoints(999)
	require.NoError(t, err)
	require.Equal(t, 0, total)
}
