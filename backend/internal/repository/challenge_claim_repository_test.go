package repository

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupChallengeClaimDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(&model.ChallengeClaim{}))
	return db
}

// 同一 (user, challenge) 首插成功，重复领取被唯一索引仲裁为 do-nothing，不报错、不双发。
func TestChallengeClaim_InsertTx_DuplicateNoSecondReward(t *testing.T) {
	db := setupChallengeClaimDB(t)
	repo := NewChallengeClaimRepository(db)

	first, err := repo.InsertTx(db, &model.ChallengeClaim{UserID: 1, ChallengeID: 9, RewardPoints: 200})
	require.NoError(t, err)
	require.True(t, first)

	second, err := repo.InsertTx(db, &model.ChallengeClaim{UserID: 1, ChallengeID: 9, RewardPoints: 200})
	require.NoError(t, err)
	require.False(t, second)

	var count int64
	db.Model(&model.ChallengeClaim{}).Where("user_id = ? AND challenge_id = ?", 1, 9).Count(&count)
	require.Equal(t, int64(1), count)
}

// GetForUser 命中返回记录，未命中返回 nil、nil（不把 ErrRecordNotFound 透传给上层）。
func TestChallengeClaim_GetForUser_FoundAndNotFound(t *testing.T) {
	db := setupChallengeClaimDB(t)
	repo := NewChallengeClaimRepository(db)

	_, err := repo.InsertTx(db, &model.ChallengeClaim{UserID: 1, ChallengeID: 9, RewardPoints: 200})
	require.NoError(t, err)

	found, err := repo.GetForUser(1, 9)
	require.NoError(t, err)
	require.NotNil(t, found)
	require.Equal(t, 200, found.RewardPoints)

	missing, err := repo.GetForUser(1, 999)
	require.NoError(t, err)
	require.Nil(t, missing)
}
