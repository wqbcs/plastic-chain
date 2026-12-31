package repository

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAppealDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Appeal{}))
	return db
}

func seedAppeal(t *testing.T, db *gorm.DB, userID uint64, status, code string, createdAt time.Time) model.Appeal {
	a := model.Appeal{
		OrderID:    100 + userID,
		UserID:     userID,
		ReasonCode: code,
		Status:     status,
		CreatedAt:  createdAt,
	}
	require.NoError(t, db.Create(&a).Error)
	return a
}

func TestAppeal_CreateDefaultsStatus(t *testing.T) {
	db := setupAppealDB(t)
	repo := NewAppealRepository(db)

	a := &model.Appeal{OrderID: 1, UserID: 1, ReasonCode: model.AppealReasonWeightDiff, Description: "重量对不上"}
	require.NoError(t, repo.Create(a))
	require.Greater(t, a.ID, uint64(0))
	require.Equal(t, model.AppealOpen, a.Status)
}

func TestAppeal_FindByID(t *testing.T) {
	db := setupAppealDB(t)
	repo := NewAppealRepository(db)
	seedAppeal(t, db, 1, model.AppealOpen, model.AppealReasonOther, time.Now())

	got, err := repo.FindByID(1)
	require.NoError(t, err)
	require.Equal(t, uint64(1), got.UserID)

	_, err = repo.FindByID(9999)
	require.Error(t, err)
}

func TestAppeal_ListByUser(t *testing.T) {
	db := setupAppealDB(t)
	repo := NewAppealRepository(db)
	seedAppeal(t, db, 1, model.AppealOpen, model.AppealReasonOther, time.Now().Add(-2*time.Hour))
	seedAppeal(t, db, 1, model.AppealResolved, model.AppealReasonWeightDiff, time.Now().Add(-1*time.Hour))
	seedAppeal(t, db, 2, model.AppealOpen, model.AppealReasonOther, time.Now())

	list, total, err := repo.ListByUser(1, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Len(t, list, 2)
	// 最新在前：第二条（-1h）排在第一条（-2h）之前
	require.Equal(t, model.AppealResolved, list[0].Status)
}

func TestAppeal_ListAllFilterStatus(t *testing.T) {
	db := setupAppealDB(t)
	repo := NewAppealRepository(db)
	seedAppeal(t, db, 1, model.AppealOpen, model.AppealReasonOther, time.Now())
	seedAppeal(t, db, 2, model.AppealOpen, model.AppealReasonOther, time.Now())
	seedAppeal(t, db, 3, model.AppealResolved, model.AppealReasonOther, time.Now())

	all, total, err := repo.ListAll("", 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(3), total)
	require.Len(t, all, 3)

	open, openTotal, err := repo.ListAll(model.AppealOpen, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(2), openTotal)
	require.Len(t, open, 2)
}

func TestAppeal_ResolveUpdates(t *testing.T) {
	db := setupAppealDB(t)
	repo := NewAppealRepository(db)
	seedAppeal(t, db, 1, model.AppealOpen, model.AppealReasonOther, time.Now())

	resolvedAt := time.Now()
	require.NoError(t, repo.Resolve(1, 7, model.AppealResolved, "维持原判定", resolvedAt))

	got, err := repo.FindByID(1)
	require.NoError(t, err)
	require.Equal(t, model.AppealResolved, got.Status)
	require.Equal(t, uint64(7), got.HandlerID)
	require.Equal(t, "维持原判定", got.Resolution)
	require.False(t, got.ResolvedAt.IsZero())

	require.Error(t, repo.Resolve(9999, 7, model.AppealResolved, "x", resolvedAt))
}

func TestAppeal_CountByStatus(t *testing.T) {
	db := setupAppealDB(t)
	repo := NewAppealRepository(db)
	seedAppeal(t, db, 1, model.AppealOpen, model.AppealReasonOther, time.Now())
	seedAppeal(t, db, 2, model.AppealOpen, model.AppealReasonOther, time.Now())
	seedAppeal(t, db, 3, model.AppealResolved, model.AppealReasonOther, time.Now())

	counts, err := repo.CountByStatus()
	require.NoError(t, err)
	require.Equal(t, int64(2), counts[model.AppealOpen])
	require.Equal(t, int64(1), counts[model.AppealResolved])
}
