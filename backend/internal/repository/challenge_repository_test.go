package repository

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupChallengeDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Challenge{}))
	return db
}

func TestChallenge_ListActive(t *testing.T) {
	db := setupChallengeDB(t)
	repo := NewChallengeRepository(db)

	now := time.Now()
	db.Create(&model.Challenge{Title: "C1", Status: "ACTIVE", StartAt: now.Add(-24 * time.Hour), EndAt: now.Add(24 * time.Hour)})
	db.Create(&model.Challenge{Title: "C2", Status: "COMPLETED", StartAt: now.Add(-48 * time.Hour), EndAt: now.Add(-24 * time.Hour)})
	db.Create(&model.Challenge{Title: "C3", Status: "ACTIVE", StartAt: now.Add(-12 * time.Hour), EndAt: now.Add(12 * time.Hour)})

	challenges, err := repo.ListActive()
	require.NoError(t, err)
	require.Len(t, challenges, 2)
}

func TestChallenge_GetByID_Success(t *testing.T) {
	db := setupChallengeDB(t)
	repo := NewChallengeRepository(db)

	challenge := &model.Challenge{
		Title: "C1",
		Status: "ACTIVE",
		StartAt: time.Now().Add(-24 * time.Hour),
		EndAt: time.Now().Add(24 * time.Hour),
	}
	db.Create(challenge)

	got, err := repo.GetByID(challenge.ID)
	require.NoError(t, err)
	require.Equal(t, challenge.ID, got.ID)
	require.Equal(t, "C1", got.Title)
}

func TestChallenge_GetByID_NotFound(t *testing.T) {
	db := setupChallengeDB(t)
	repo := NewChallengeRepository(db)

	_, err := repo.GetByID(99999)
	require.Error(t, err)
}

func TestChallenge_SeedIfEmpty_Empty(t *testing.T) {
	db := setupChallengeDB(t)
	repo := NewChallengeRepository(db)
	// Table is empty, should seed
	err := repo.SeedIfEmpty()
	require.NoError(t, err)
	// Should have created at least 2 challenges
	var count int64
	db.Model(&model.Challenge{}).Count(&count)
	require.GreaterOrEqual(t, count, int64(2))
}

func TestChallenge_SeedIfEmpty_AlreadyPopulated(t *testing.T) {
	db := setupChallengeDB(t)
	repo := NewChallengeRepository(db)
	// Pre-populate with one challenge
	db.Create(&model.Challenge{
		Title:   "Pre-seeded",
		Status:  "ACTIVE",
		StartAt: time.Now().Add(-24 * time.Hour),
		EndAt:   time.Now().Add(24 * time.Hour),
	})
	// SeedIfEmpty should be no-op
	err := repo.SeedIfEmpty()
	require.NoError(t, err)
	var count int64
	db.Model(&model.Challenge{}).Count(&count)
	require.Equal(t, int64(1), count)
}
