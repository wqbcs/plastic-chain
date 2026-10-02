package repository

import (
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupVerifyEffectRepo(t *testing.T) (*gorm.DB, *VerifyEffectRepository) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	err = db.AutoMigrate(&model.VerifyEffect{})
	require.NoError(t, err)
	return db, NewVerifyEffectRepository(db)
}

func TestVerifyEffect_CreateOrIgnoreUpsert_New(t *testing.T) {
	_, repo := setupVerifyEffectRepo(t)
	effect := &model.VerifyEffect{
		OrderID:    1,
		UserID:     10,
		EffectType: model.VerifyEffectPoints,
		AmountPts:  100,
		Status:     model.VerifyEffectPending,
	}
	err := repo.CreateOrIgnoreUpsert(effect)
	require.NoError(t, err)
	require.Greater(t, effect.ID, uint64(0))
}

func TestVerifyEffect_CreateOrIgnoreUpsert_DuplicateSuccess(t *testing.T) {
	db, repo := setupVerifyEffectRepo(t)
	effect := &model.VerifyEffect{
		OrderID:    1,
		UserID:     10,
		EffectType: model.VerifyEffectPoints,
		AmountPts:  100,
		Status:     model.VerifyEffectSuccess,
	}
	db.Create(effect)

	// Replay with same data — should be a no-op
	err := repo.CreateOrIgnoreUpsert(effect)
	require.NoError(t, err)
	// Status should remain SUCCESS
	got, _ := repo.GetByOrderType(1, model.VerifyEffectPoints)
	require.Equal(t, model.VerifyEffectSuccess, got.Status)
}

func TestVerifyEffect_CreateOrIgnoreUpsert_UpdateFailed(t *testing.T) {
	db, repo := setupVerifyEffectRepo(t)
	effect := &model.VerifyEffect{
		OrderID:    1,
		UserID:     10,
		EffectType: model.VerifyEffectPoints,
		AmountPts:  100,
		Status:     model.VerifyEffectFailed,
		LastError:  "timeout",
		Attempts:   1,
	}
	db.Create(effect)

	// Update with new attempt
	effect.AmountPts = 150
	effect.Status = model.VerifyEffectPending
	effect.LastError = ""
	effect.Attempts = 0
	err := repo.CreateOrIgnoreUpsert(effect)
	require.NoError(t, err)

	got, _ := repo.GetByOrderType(1, model.VerifyEffectPoints)
	require.Equal(t, model.VerifyEffectPending, got.Status)
	require.Equal(t, 150, got.AmountPts)
	require.Equal(t, "", got.LastError)
}

func TestVerifyEffect_GetByOrderType(t *testing.T) {
	db, repo := setupVerifyEffectRepo(t)
	effect := &model.VerifyEffect{OrderID: 1, UserID: 10, EffectType: model.VerifyEffectCarbon, AmountKg: 5.5, Status: model.VerifyEffectSuccess}
	db.Create(effect)

	got, err := repo.GetByOrderType(1, model.VerifyEffectCarbon)
	require.NoError(t, err)
	require.Equal(t, effect.ID, got.ID)
	require.Equal(t, 5.5, got.AmountKg)
}

func TestVerifyEffect_GetByOrderType_NotFound(t *testing.T) {
	_, repo := setupVerifyEffectRepo(t)
	_, err := repo.GetByOrderType(999, model.VerifyEffectPoints)
	require.Error(t, err)
	require.Equal(t, errcode.ErrNotFound, err)
}

func TestVerifyEffect_MarkSuccess(t *testing.T) {
	db, repo := setupVerifyEffectRepo(t)
	effect := &model.VerifyEffect{OrderID: 1, UserID: 10, EffectType: model.VerifyEffectStock, AmountKg: 10, Status: model.VerifyEffectPending, Attempts: 0}
	db.Create(effect)

	err := repo.MarkSuccess(1, model.VerifyEffectStock)
	require.NoError(t, err)

	got, _ := repo.GetByOrderType(1, model.VerifyEffectStock)
	require.Equal(t, model.VerifyEffectSuccess, got.Status)
	require.Equal(t, 1, got.Attempts)
	require.Equal(t, "", got.LastError)
}

func TestVerifyEffect_MarkFailed(t *testing.T) {
	db, repo := setupVerifyEffectRepo(t)
	effect := &model.VerifyEffect{OrderID: 1, UserID: 10, EffectType: model.VerifyEffectPoints, AmountPts: 50, Status: model.VerifyEffectPending, Attempts: 0}
	db.Create(effect)

	err := repo.MarkFailed(1, model.VerifyEffectPoints, "database timeout")
	require.NoError(t, err)

	got, _ := repo.GetByOrderType(1, model.VerifyEffectPoints)
	require.Equal(t, model.VerifyEffectFailed, got.Status)
	require.Equal(t, "database timeout", got.LastError)
	require.Equal(t, 1, got.Attempts)
}

func TestVerifyEffect_ListPending(t *testing.T) {
	db, repo := setupVerifyEffectRepo(t)
	db.Create(&model.VerifyEffect{OrderID: 1, UserID: 10, EffectType: model.VerifyEffectPoints, Status: model.VerifyEffectPending})
	db.Create(&model.VerifyEffect{OrderID: 2, UserID: 10, EffectType: model.VerifyEffectStock, Status: model.VerifyEffectPending})
	db.Create(&model.VerifyEffect{OrderID: 3, UserID: 10, EffectType: model.VerifyEffectCarbon, Status: model.VerifyEffectSuccess})

	pending, err := repo.ListPending(10)
	require.NoError(t, err)
	require.Len(t, pending, 2)
}

func TestVerifyEffect_CountByStatus(t *testing.T) {
	db, repo := setupVerifyEffectRepo(t)
	db.Create(&model.VerifyEffect{OrderID: 1, UserID: 10, EffectType: model.VerifyEffectPoints, Status: model.VerifyEffectSuccess})
	db.Create(&model.VerifyEffect{OrderID: 1, UserID: 10, EffectType: model.VerifyEffectStock, Status: model.VerifyEffectSuccess})
	db.Create(&model.VerifyEffect{OrderID: 1, UserID: 10, EffectType: model.VerifyEffectCarbon, Status: model.VerifyEffectFailed})

	success, failed, err := repo.CountByStatus(1)
	require.NoError(t, err)
	require.Equal(t, int64(2), success)
	require.Equal(t, int64(1), failed)
}

func TestVerifyEffect_CountByStatus_Empty(t *testing.T) {
	_, repo := setupVerifyEffectRepo(t)
	success, failed, err := repo.CountByStatus(999)
	require.NoError(t, err)
	require.Equal(t, int64(0), success)
	require.Equal(t, int64(0), failed)
}
