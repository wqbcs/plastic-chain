package repository

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupTaskClaimDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(&model.TaskClaim{}))
	return db
}

// 同一 (user, task, period) 首插成功，重复领取 do-nothing，不报错。
func TestTaskClaim_InsertTx_DuplicateNoSecondReward(t *testing.T) {
	db := setupTaskClaimDB(t)
	repo := NewTaskClaimRepository(db)

	first, err := repo.InsertTx(db, &model.TaskClaim{UserID: 1, TaskID: 3, PeriodKey: "2026-12-29", RewardPoints: 10})
	require.NoError(t, err)
	require.True(t, first)

	second, err := repo.InsertTx(db, &model.TaskClaim{UserID: 1, TaskID: 3, PeriodKey: "2026-12-29", RewardPoints: 10})
	require.NoError(t, err)
	require.False(t, second)
}

// ListForUserInPeriods 按 period_key 集合过滤；空键集合返回 nil，不查库。
func TestTaskClaim_ListForUserInPeriods(t *testing.T) {
	db := setupTaskClaimDB(t)
	repo := NewTaskClaimRepository(db)

	_, err := repo.InsertTx(db, &model.TaskClaim{UserID: 1, TaskID: 3, PeriodKey: "2026-12-29"})
	require.NoError(t, err)
	_, err = repo.InsertTx(db, &model.TaskClaim{UserID: 1, TaskID: 4, PeriodKey: "2026-12-30"})
	require.NoError(t, err)
	_, err = repo.InsertTx(db, &model.TaskClaim{UserID: 2, TaskID: 3, PeriodKey: "2026-12-29"})
	require.NoError(t, err)

	listed, err := repo.ListForUserInPeriods(1, []string{"2026-12-29", "2026-12-30"})
	require.NoError(t, err)
	require.Len(t, listed, 2)
	for _, c := range listed {
		require.Equal(t, uint64(1), c.UserID)
	}

	none, err := repo.ListForUserInPeriods(1, nil)
	require.NoError(t, err)
	require.Nil(t, none)
}
