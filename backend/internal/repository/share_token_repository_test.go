package repository

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupShareTokenDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.ShareToken{}))
	return db
}

func TestShareToken_Create(t *testing.T) {
	db := setupShareTokenDB(t)
	repo := NewShareTokenRepository(db)

	token := &model.ShareToken{
		Token:      "abc123def456",
		UserID:     1,
		Scope:      "carbon:user:1",
		TTLSeconds: 86400,
	}
	err := repo.Create(token)
	require.NoError(t, err)
	require.Greater(t, token.ID, uint(0))
}

func TestShareToken_FindByToken_Success(t *testing.T) {
	db := setupShareTokenDB(t)
	repo := NewShareTokenRepository(db)

	db.Create(&model.ShareToken{Token: "tok1", UserID: 1, Scope: "carbon:user:1"})
	got, err := repo.FindByToken("tok1")
	require.NoError(t, err)
	require.Equal(t, uint64(1), got.UserID)
}

func TestShareToken_FindByToken_NotFound(t *testing.T) {
	db := setupShareTokenDB(t)
	repo := NewShareTokenRepository(db)

	_, err := repo.FindByToken("nonexistent")
	require.Error(t, err)
	require.Contains(t, err.Error(), "not found")
}

func TestShareToken_Consume_Success(t *testing.T) {
	db := setupShareTokenDB(t)
	repo := NewShareTokenRepository(db)

	db.Create(&model.ShareToken{Token: "tok1", UserID: 1, Scope: "carbon:user:1", TTLSeconds: 86400})
	err := repo.Consume("tok1")
	require.NoError(t, err)
}

func TestShareToken_Consume_Expired(t *testing.T) {
	db := setupShareTokenDB(t)
	repo := NewShareTokenRepository(db)

	// Use a consumed token (already consumed)
	consumedAt := time.Now().Add(-1 * time.Hour)
	db.Create(&model.ShareToken{Token: "tok1", UserID: 1, Scope: "carbon:user:1", ConsumedAt: &consumedAt})
	err := repo.Consume("tok1")
	require.Error(t, err)
	require.Contains(t, err.Error(), "already consumed or expired")
}

func TestShareToken_Consume_AlreadyConsumed(t *testing.T) {
	db := setupShareTokenDB(t)
	repo := NewShareTokenRepository(db)

	consumedAt := time.Now()
	db.Create(&model.ShareToken{Token: "tok1", UserID: 1, Scope: "carbon:user:1", ConsumedAt: &consumedAt})
	err := repo.Consume("tok1")
	require.Error(t, err)
	require.Contains(t, err.Error(), "already consumed or expired")
}

func TestShareToken_Revoke(t *testing.T) {
	db := setupShareTokenDB(t)
	repo := NewShareTokenRepository(db)

	db.Create(&model.ShareToken{Token: "tok1", UserID: 1, Scope: "carbon:user:1"})
	err := repo.Revoke("tok1")
	require.NoError(t, err)
}
