package repository

import (
	"fmt"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
)

// batchTestDB builds an in-memory sqlite DB with the ProductionBatch table only.
func batchTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(&model.ProductionBatch{}))
	return db
}

// TestProductionBatchCreateAndFind verifies persistence + not-found sentinel.
func TestProductionBatchCreateAndFind(t *testing.T) {
	db := batchTestDB(t)
	repo := NewProductionBatchRepository(db)

	b := &model.ProductionBatch{
		BatchNo:      "PB-20240101-000001",
		OrgID:        10,
		MaterialType: "PET",
		Status:       model.BatchPending,
	}
	require.NoError(t, repo.Create(b))
	require.NotZero(t, b.ID)

	got, err := repo.FindByID(b.ID)
	require.NoError(t, err)
	require.Equal(t, "PET", got.MaterialType)
	require.Equal(t, uint64(10), got.OrgID)

	_, err = repo.FindByID(99999)
	require.ErrorIs(t, err, errcode.ErrBatchNotFound)
}

// TestProductionBatchListOrgIsolation verifies org-scoped data isolation, the
// org==0 guard (no leak), status + keyword filters, and seeded-count behaviour.
func TestProductionBatchListOrgIsolation(t *testing.T) {
	db := batchTestDB(t)
	repo := NewProductionBatchRepository(db)

	// orgID == 0 yields an empty result set (never leaks across shops).
	rows, total, err := repo.ListFilter(dto.ListQuery{Page: 1, PageSize: 20}, 0, "")
	require.NoError(t, err)
	require.Equal(t, int64(0), total)
	require.Empty(t, rows)

	// TraceCode carries a uniqueIndex; assign distinct values to satisfy it.
	require.NoError(t, db.Create(&model.ProductionBatch{BatchNo: "PB-A1", OrgID: 10, MaterialType: "PET", Status: model.BatchPending, TraceCode: "TR-A1"}).Error)
	require.NoError(t, db.Create(&model.ProductionBatch{BatchNo: "PB-A2", OrgID: 10, MaterialType: "HDPE", Status: model.BatchProducing, TraceCode: "TR-A2"}).Error)
	require.NoError(t, db.Create(&model.ProductionBatch{BatchNo: "PB-B1", OrgID: 20, MaterialType: "PET", Status: model.BatchPending, TraceCode: "TR-B1"}).Error)

	// Org 10 sees exactly its 2 batches.
	_, total, err = repo.ListFilter(dto.ListQuery{Page: 1, PageSize: 20}, 10, "")
	require.NoError(t, err)
	require.Equal(t, int64(2), total)

	// Status filter within org 10 -> 1 (PRODUCING).
	rows, total, err = repo.ListFilter(dto.ListQuery{Page: 1, PageSize: 20}, 10, model.BatchProducing)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Equal(t, "PB-A2", rows[0].BatchNo)

	// Keyword filter by material_type.
	rows, total, err = repo.ListFilter(dto.ListQuery{Page: 1, PageSize: 20, Keyword: "HDPE"}, 10, "")
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Equal(t, "PB-A2", rows[0].BatchNo)

	// Org 20 is isolated from org 10's rows.
	rows, total, err = repo.ListFilter(dto.ListQuery{Page: 1, PageSize: 20}, 20, "")
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Equal(t, "PB-B1", rows[0].BatchNo)
}

// TestProductionBatchAdvanceStatus verifies status + operator_id writes.
func TestProductionBatchAdvanceStatus(t *testing.T) {
	db := batchTestDB(t)
	repo := NewProductionBatchRepository(db)

	b := &model.ProductionBatch{BatchNo: "PB-X", OrgID: 10, Status: model.BatchPending}
	require.NoError(t, repo.Create(b))

	require.NoError(t, repo.AdvanceStatus(b.ID, model.BatchProducing, 7))
	got, err := repo.FindByID(b.ID)
	require.NoError(t, err)
	require.Equal(t, model.BatchProducing, got.Status)
	require.Equal(t, uint64(7), got.OperatorID)
}

// TestProductionBatchRecordOutput verifies dual metering + status -> DONE + trace code.
func TestProductionBatchRecordOutput(t *testing.T) {
	db := batchTestDB(t)
	repo := NewProductionBatchRepository(db)

	b := &model.ProductionBatch{BatchNo: "PB-Y", OrgID: 10, Status: model.BatchPending}
	require.NoError(t, repo.Create(b))

	require.NoError(t, repo.RecordOutput(b.ID, 100, 80, "环保颗粒", "TRabcd1234"))
	got, err := repo.FindByID(b.ID)
	require.NoError(t, err)
	require.Equal(t, model.BatchDone, got.Status)
	require.Equal(t, 100.0, got.InputKg)
	require.Equal(t, 80.0, got.OutputKg)
	require.Equal(t, "TRabcd1234", got.TraceCode)
	require.Equal(t, "环保颗粒", got.ProductName)
}

// TestProductionBatchExistsTraceCode verifies the pre-check helper.
func TestProductionBatchExistsTraceCode(t *testing.T) {
	db := batchTestDB(t)
	repo := NewProductionBatchRepository(db)

	b := &model.ProductionBatch{BatchNo: "PB-Z", OrgID: 10, Status: model.BatchDone, TraceCode: "TRused0001"}
	require.NoError(t, repo.Create(b))

	exists, err := repo.ExistsTraceCode("TRused0001")
	require.NoError(t, err)
	require.True(t, exists)

	exists, err = repo.ExistsTraceCode("TRfree0002")
	require.NoError(t, err)
	require.False(t, exists)
}

// TestProductionBatchSortWhitelist verifies the sort white-list rejects an
// injection-style column (falls back to the safe default) and honours a valid one.
func TestProductionBatchSortWhitelist(t *testing.T) {
	db := batchTestDB(t)
	repo := NewProductionBatchRepository(db)

	for i := 0; i < 3; i++ {
		require.NoError(t, db.Create(&model.ProductionBatch{
			BatchNo:      fmt.Sprintf("PB-S%d", i),
			OrgID:        10,
			MaterialType: fmt.Sprintf("M%d", i),
			Status:       model.BatchPending,
			TraceCode:    fmt.Sprintf("TR-S%d", i),
		}).Error)
	}

	// Injection attempt: unknown column must NOT error and must fall back to default.
	rows, _, err := repo.ListFilter(dto.ListQuery{
		Page: 1, PageSize: 20,
		OrderBy:  "material_type; DROP TABLE production_batches;--",
		OrderDir: "ASC",
	}, 10, "")
	require.NoError(t, err, "injection-style sort column must be ignored, not error")
	require.Len(t, rows, 3)

	// Valid white-listed column sorts deterministically.
	rows, _, err = repo.ListFilter(dto.ListQuery{
		Page: 1, PageSize: 20, OrderBy: "batch_no", OrderDir: "ASC",
	}, 10, "")
	require.NoError(t, err)
	require.Len(t, rows, 3)
	assert.Equal(t, "PB-S0", rows[0].BatchNo)
	assert.Equal(t, "PB-S2", rows[2].BatchNo)
}
