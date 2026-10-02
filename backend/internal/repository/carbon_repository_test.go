package repository

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupCarbonDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.CarbonAccount{}))
	return db
}

func TestCarbon_GetOrCreate_Success(t *testing.T) {
	db := setupCarbonDB(t)
	repo := NewCarbonRepository(db)

	account, err := repo.GetOrCreate(1)
	require.NoError(t, err)
	require.NotNil(t, account)
	require.Equal(t, uint64(1), account.UserID)
	require.Equal(t, "BRONZE", account.BadgeLevel)
	require.NotZero(t, account.ID)
}

func TestCarbon_GetOrCreate_AlreadyExists(t *testing.T) {
	db := setupCarbonDB(t)
	repo := NewCarbonRepository(db)

	account1, _ := repo.GetOrCreate(1)
	account2, _ := repo.GetOrCreate(1)
	require.Equal(t, account1.ID, account2.ID)
}

func TestCarbon_UpdateProgress_Bronze(t *testing.T) {
	db := setupCarbonDB(t)
	repo := NewCarbonRepository(db)

	_, _ = repo.GetOrCreate(1)
	require.NoError(t, repo.UpdateProgress(1, 5.0, 1))

	got, _ := repo.GetOrCreate(1)
	require.Equal(t, "BRONZE", got.BadgeLevel)
}

func TestCarbon_UpdateProgress_Silver(t *testing.T) {
	db := setupCarbonDB(t)
	repo := NewCarbonRepository(db)

	_, _ = repo.GetOrCreate(1)
	require.NoError(t, repo.UpdateProgress(1, 25.0, 2))

	got, _ := repo.GetOrCreate(1)
	require.Equal(t, "SILVER", got.BadgeLevel)
}

func TestCarbon_UpdateProgress_Gold(t *testing.T) {
	db := setupCarbonDB(t)
	repo := NewCarbonRepository(db)

	_, _ = repo.GetOrCreate(1)
	require.NoError(t, repo.UpdateProgress(1, 100.0, 3))

	got, _ := repo.GetOrCreate(1)
	require.Equal(t, "DIAMOND", got.BadgeLevel)
}

func TestCarbon_CarbonForUser(t *testing.T) {
	db := setupCarbonDB(t)
	repo := NewCarbonRepository(db)

	account, _ := repo.GetOrCreate(1)
	account.TotalCarbonReductionKg = 25.5
	require.NoError(t, db.Save(account).Error)

	score, err := repo.CarbonForUser(1)
	require.NoError(t, err)
	require.Equal(t, 25.5, score)
}

func TestCarbon_CarbonForUser_NotFound(t *testing.T) {
	db := setupCarbonDB(t)
	repo := NewCarbonRepository(db)

	score, err := repo.CarbonForUser(999)
	require.NoError(t, err)
	require.Equal(t, float64(0), score)
}
