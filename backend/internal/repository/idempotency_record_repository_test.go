package repository

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupIdempotencyRecordDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(&model.IdempotencyRecord{}))
	return db
}

func TestIdempotencyRecord_Create(t *testing.T) {
	db := setupIdempotencyRecordDB(t)
	repo := NewIdempotencyRecordRepository(db)

	record := &model.IdempotencyRecord{
		Key:              "key_test_1",
		Endpoint:         "/api/test",
		UserID:           1,
		ResponseSnapshot: `{"success":true}`,
		StatusCode:       200,
		ExpiresAt:        time.Now().Add(24 * time.Hour),
	}
	err := repo.Create(record)
	require.NoError(t, err)
	require.Greater(t, record.ID, uint64(0))
}

func TestIdempotencyRecord_GetByKey_Success(t *testing.T) {
	db := setupIdempotencyRecordDB(t)
	repo := NewIdempotencyRecordRepository(db)

	db.Create(&model.IdempotencyRecord{
		Key:              "key_get_1",
		Endpoint:         "/api/get",
		UserID:           2,
		ResponseSnapshot: `{"data":"test"}`,
		StatusCode:       200,
		ExpiresAt:        time.Now().Add(24 * time.Hour),
	})

	got, err := repo.GetByKey("key_get_1")
	require.NoError(t, err)
	require.Equal(t, "key_get_1", got.Key)
	require.Equal(t, uint64(2), got.UserID)
}

func TestIdempotencyRecord_GetByKey_NotFound(t *testing.T) {
	db := setupIdempotencyRecordDB(t)
	repo := NewIdempotencyRecordRepository(db)

	_, err := repo.GetByKey("nonexistent_key")
	require.Error(t, err)
}

func TestIdempotencyRecord_DeleteExpired(t *testing.T) {
	db := setupIdempotencyRecordDB(t)
	repo := NewIdempotencyRecordRepository(db)

	now := time.Now()
	// Create expired record
	db.Create(&model.IdempotencyRecord{
		Key:        "expired_1",
		Endpoint:   "/api/expired",
		UserID:     1,
		StatusCode: 200,
		ExpiresAt:  now.Add(-2 * time.Hour),
	})
	// Create non-expired record
	db.Create(&model.IdempotencyRecord{
		Key:        "active_1",
		Endpoint:   "/api/active",
		UserID:     1,
		StatusCode: 200,
		ExpiresAt:  now.Add(24 * time.Hour),
	})

	affected, err := repo.DeleteExpired(now)
	require.NoError(t, err)
	require.Equal(t, int64(1), affected)

	// Verify active record still exists
	_, err = repo.GetByKey("active_1")
	require.NoError(t, err)
}
