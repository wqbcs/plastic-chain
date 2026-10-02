package repository

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupRefreshTokenDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(&model.RefreshToken{}))
	return db
}

func TestRefreshToken_Store(t *testing.T) {
	db := setupRefreshTokenDB(t)
	repo := NewRefreshTokenRepository(db)

	err := repo.Store(1, "hash_token_abc", time.Now().Add(24*time.Hour))
	require.NoError(t, err)

	rt, err := repo.GetByUserID(1)
	require.NoError(t, err)
	require.Equal(t, uint64(1), rt.UserID)
}

func TestRefreshToken_GetByUserID_Success(t *testing.T) {
	db := setupRefreshTokenDB(t)
	repo := NewRefreshTokenRepository(db)

	err := repo.Store(2, "hash_token_xyz", time.Now().Add(48*time.Hour))
	require.NoError(t, err)

	rt, err := repo.GetByUserID(2)
	require.NoError(t, err)
	require.Equal(t, uint64(2), rt.UserID)
	require.Greater(t, rt.ExpiresAt.Unix(), time.Now().Add(-24*time.Hour).Unix())
}

func TestRefreshToken_GetByUserID_NotFound(t *testing.T) {
	db := setupRefreshTokenDB(t)
	repo := NewRefreshTokenRepository(db)

	_, err := repo.GetByUserID(99999)
	require.Equal(t, errcode.ErrNotFound, err)
}

func TestRefreshToken_DeleteByUserID(t *testing.T) {
	db := setupRefreshTokenDB(t)
	repo := NewRefreshTokenRepository(db)

	repo.Store(3, "hash_token_1", time.Now().Add(24*time.Hour))
	repo.Store(3, "hash_token_2", time.Now().Add(48*time.Hour))

	err := repo.DeleteByUserID(3)
	require.NoError(t, err)

	_, err = repo.GetByUserID(3)
	require.Equal(t, errcode.ErrNotFound, err)
}

func TestRefreshToken_DeleteByUserID_NoTokens(t *testing.T) {
	db := setupRefreshTokenDB(t)
	repo := NewRefreshTokenRepository(db)

	// Should not error even if no tokens exist
	err := repo.DeleteByUserID(99999)
	require.NoError(t, err)
}

func TestRefreshToken_GetByUserID_MostRecent(t *testing.T) {
	db := setupRefreshTokenDB(t)
	repo := NewRefreshTokenRepository(db)

	// Store multiple tokens for same user with different expirations
	repo.Store(4, "hash_old", time.Now().Add(24*time.Hour))
	time.Sleep(10 * time.Millisecond) // Ensure different CreatedAt
	repo.Store(4, "hash_new", time.Now().Add(48*time.Hour))

	rt, err := repo.GetByUserID(4)
	require.NoError(t, err)
	require.Equal(t, "hash_new", rt.TokenHash) // Should return most recent
}
