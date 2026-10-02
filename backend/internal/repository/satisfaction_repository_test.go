package repository

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupSatisfactionDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.SatisfactionSurvey{}))
	return db
}

func TestSatisfaction_Create(t *testing.T) {
	db := setupSatisfactionDB(t)
	repo := NewSatisfactionRepository(db)

	npsScore := 9
	s := &model.SatisfactionSurvey{
		UserID:   1,
		Scope:    "global",
		NpsScore: &npsScore,
		Comment:  "Great service!",
	}
	err := repo.Create(s)
	require.NoError(t, err)
	require.Greater(t, s.ID, uint64(0))
}

func TestSatisfaction_ListByScope(t *testing.T) {
	db := setupSatisfactionDB(t)
	repo := NewSatisfactionRepository(db)

	now := time.Now()
	nps1 := 9
	nps2 := 8
	db.Create(&model.SatisfactionSurvey{UserID: 1, Scope: "global", NpsScore: &nps1, CreatedAt: now.Add(-2 * time.Hour)})
	db.Create(&model.SatisfactionSurvey{UserID: 2, Scope: "global", NpsScore: &nps2, CreatedAt: now.Add(-1 * time.Hour)})
	nps3 := 7
	db.Create(&model.SatisfactionSurvey{UserID: 3, Scope: "local", NpsScore: &nps3, CreatedAt: now})

	list, err := repo.ListByScope("global")
	require.NoError(t, err)
	require.Len(t, list, 2)
	require.Equal(t, uint64(1), list[0].UserID)
	require.Equal(t, uint64(2), list[1].UserID)
}

func TestSatisfaction_CountByUserSince(t *testing.T) {
	db := setupSatisfactionDB(t)
	repo := NewSatisfactionRepository(db)

	now := time.Now()
	nps1 := 9
	nps2 := 8
	db.Create(&model.SatisfactionSurvey{UserID: 1, Scope: "global", NpsScore: &nps1, CreatedAt: now.Add(-2 * time.Hour)})
	db.Create(&model.SatisfactionSurvey{UserID: 1, Scope: "global", NpsScore: &nps2, CreatedAt: now.Add(-1 * time.Hour)})
	nps3 := 7
	db.Create(&model.SatisfactionSurvey{UserID: 1, Scope: "global", NpsScore: &nps3, CreatedAt: now.Add(-30 * 24 * time.Hour)})

	count, err := repo.CountByUserSince(1, now.Add(-7*24*time.Hour))
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
}
