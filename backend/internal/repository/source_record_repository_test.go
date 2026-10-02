package repository

import (
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupSourceRecordRepo(t *testing.T) (*gorm.DB, *SourceRecordRepository) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	err = db.AutoMigrate(&model.SourceRecord{})
	require.NoError(t, err)
	return db, NewSourceRecordRepository(db)
}

func TestSourceRecord_Create(t *testing.T) {
	_, repo := setupSourceRecordRepo(t)
	rec := &model.SourceRecord{
		ProductID: 1,
		Stage:     "PRODUCTION",
		StageData: `{"batch":"B001"}`,
		Operator:  "SYSTEM",
	}
	err := repo.Create(rec)
	require.NoError(t, err)
	require.Greater(t, rec.ID, uint64(0))
	require.False(t, rec.CreatedAt.IsZero())
}

func TestSourceRecord_FindByID(t *testing.T) {
	db, repo := setupSourceRecordRepo(t)
	rec := &model.SourceRecord{ProductID: 1, Stage: "RECYCLING", StageData: `{}`, Operator: "USER1"}
	db.Create(rec)

	got, err := repo.FindByID(rec.ID)
	require.NoError(t, err)
	require.Equal(t, rec.ProductID, got.ProductID)
	require.Equal(t, "RECYCLING", got.Stage)
}

func TestSourceRecord_FindByID_NotFound(t *testing.T) {
	_, repo := setupSourceRecordRepo(t)
	_, err := repo.FindByID(999)
	require.Error(t, err)
	require.Equal(t, errcode.ErrNotFound, err)
}

func TestSourceRecord_ListByProductID(t *testing.T) {
	db, repo := setupSourceRecordRepo(t)
	db.Create(&model.SourceRecord{ProductID: 1, Stage: "PRODUCTION", StageData: `{}`, Operator: "SYSTEM"})
	db.Create(&model.SourceRecord{ProductID: 1, Stage: "RECYCLING", StageData: `{}`, Operator: "SYSTEM"})
	db.Create(&model.SourceRecord{ProductID: 2, Stage: "PRODUCTION", StageData: `{}`, Operator: "SYSTEM"})

	records, err := repo.ListByProductID(1)
	require.NoError(t, err)
	require.Len(t, records, 2)
	require.Equal(t, "PRODUCTION", records[0].Stage)
	require.Equal(t, "RECYCLING", records[1].Stage)
}

func TestSourceRecord_ListByProductID_Empty(t *testing.T) {
	_, repo := setupSourceRecordRepo(t)
	records, err := repo.ListByProductID(999)
	require.NoError(t, err)
	require.Empty(t, records)
}
