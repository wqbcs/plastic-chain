package service

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupShareTokenDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(&model.ShareToken{}))
	return db
}

func TestNewShareTokenService(t *testing.T) {
	db := setupShareTokenDB(t)
	repo := repository.NewShareTokenRepository(db)
	svc := NewShareTokenService(repo)
	require.NotNil(t, svc)
	assert.NotNil(t, svc.repo)
}

func TestShareToken_Generate(t *testing.T) {
	db := setupShareTokenDB(t)
	repo := repository.NewShareTokenRepository(db)
	svc := NewShareTokenService(repo)

	t.Run("generate with default TTL", func(t *testing.T) {
		token, err := svc.Generate(1, "carbon:user:1", 0)
		require.NoError(t, err)
		require.NotNil(t, token)
		assert.NotEmpty(t, token.Token)
		assert.Equal(t, uint64(1), token.UserID)
		assert.Equal(t, "carbon:user:1", token.Scope)
		assert.Equal(t, 86400, token.TTLSeconds)
		assert.Nil(t, token.ConsumedAt)
	})

	t.Run("generate with custom TTL", func(t *testing.T) {
		token, err := svc.Generate(2, "carbon:user:2", 3600)
		require.NoError(t, err)
		require.NotNil(t, token)
		assert.Equal(t, 3600, token.TTLSeconds)
	})
}

func TestShareToken_Verify(t *testing.T) {
	db := setupShareTokenDB(t)
	repo := repository.NewShareTokenRepository(db)
	svc := NewShareTokenService(repo)

	token, err := svc.Generate(1, "carbon:user:1", 86400)
	require.NoError(t, err)

	t.Run("verify valid token", func(t *testing.T) {
		userID, err := svc.Verify(token.Token)
		require.NoError(t, err)
		assert.Equal(t, uint64(1), userID)
	})

	t.Run("verify non-existent token", func(t *testing.T) {
		_, err := svc.Verify("non-existent-token")
		assert.Error(t, err)
	})
}

func TestShareToken_Consume(t *testing.T) {
	db := setupShareTokenDB(t)
	repo := repository.NewShareTokenRepository(db)
	svc := NewShareTokenService(repo)

	token, err := svc.Generate(1, "carbon:user:1", 86400)
	require.NoError(t, err)

	t.Run("consume valid token", func(t *testing.T) {
		err := svc.Consume(token.Token)
		require.NoError(t, err)
	})

	t.Run("consume already consumed token", func(t *testing.T) {
		err := svc.Consume(token.Token)
		assert.Error(t, err)
	})
}

func TestShareToken_Revoke(t *testing.T) {
	db := setupShareTokenDB(t)
	repo := repository.NewShareTokenRepository(db)
	svc := NewShareTokenService(repo)

	token, err := svc.Generate(1, "carbon:user:1", 86400)
	require.NoError(t, err)

	t.Run("revoke valid token", func(t *testing.T) {
		err := svc.Revoke(token.Token)
		require.NoError(t, err)
	})

	t.Run("verify revoked token is inactive", func(t *testing.T) {
		_, err := svc.Verify(token.Token)
		assert.Error(t, err)
	})

	t.Run("revoke non-existent token", func(t *testing.T) {
		// Revoke silently succeeds even for non-existent tokens (no rows affected)
		err := svc.Revoke("non-existent-token")
		require.NoError(t, err)
	})
}
