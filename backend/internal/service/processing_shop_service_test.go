package service

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/errcode"
)

// newProcessingShopDB migrates the tables the processing-shop service touches.
func newProcessingShopDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(
		&model.ProductionBatch{},
		&model.Organization{},
		&model.SourceRecord{},
		&model.SysConfig{},
	))
	return db
}

// seedProcessingShopData creates a PROCESSING_SHOP org bound to admin 1, a
// second (unbound) shop org, and a raw-material SourceRecord for product binding.
func seedProcessingShopData(t *testing.T, db *gorm.DB) (shopOrgID, otherShopOrgID, sourceRecordID uint64) {
	t.Helper()
	shop := &model.Organization{Name: "绿源加工坊", Type: model.OrgTypeProcessingShop, Status: "ACTIVE"}
	require.NoError(t, db.Create(shop).Error)
	other := &model.Organization{Name: "其他工厂", Type: model.OrgTypeProcessingShop, Status: "ACTIVE"}
	require.NoError(t, db.Create(other).Error)
	src := &model.SourceRecord{ProductID: 5, Stage: "RAW", StageData: "{}", Operator: "SYSTEM"}
	require.NoError(t, db.Create(src).Error)
	// Bind admin 1 to the first shop.
	require.NoError(t, db.Create(&model.SysConfig{
		ConfigKey:   fmt.Sprintf("shop.operator.%d", 1),
		ConfigValue: strconv.FormatUint(shop.ID, 10),
	}).Error)
	return shop.ID, other.ID, src.ID
}

func newProcessingShopSvc(db *gorm.DB) ProcessingShopService {
	return NewProcessingShopService(
		repository.NewProductionBatchRepository(db),
		repository.NewOrganizationRepository(db),
		repository.NewSourceRecordRepository(db),
		repository.NewSysConfigRepository(db),
		nil, // F-A: passport svc disabled in tests
	)
}

// TestProcessingShopUnboundAdmin verifies a missing shop binding is rejected.
func TestProcessingShopUnboundAdmin(t *testing.T) {
	db := newProcessingShopDB(t)
	seedProcessingShopData(t, db)
	svc := newProcessingShopSvc(db)

	// Admin 999 has no SysConfig binding -> ErrShopNotBound on every write path.
	_, err := svc.AllocateBatch(999, AllocateBatchReq{MaterialType: "PET"})
	require.ErrorIs(t, err, errcode.ErrShopNotBound)

	_, _, err = svc.ListBatches(999, dto.ListQuery{Page: 1, PageSize: 20})
	require.ErrorIs(t, err, errcode.ErrShopNotBound)

	_, err = svc.GetBatch(999, 1)
	require.ErrorIs(t, err, errcode.ErrShopNotBound)
}

// TestProcessingShopAllocate verifies a PENDING batch is created for the bound shop.
func TestProcessingShopAllocate(t *testing.T) {
	db := newProcessingShopDB(t)
	shopID, _, srcID := seedProcessingShopData(t, db)
	svc := newProcessingShopSvc(db)

	b, err := svc.AllocateBatch(1, AllocateBatchReq{
		MaterialType:   "PET",
		ProductName:    "再生颗粒",
		SourceRecordID: srcID,
		Remark:         "首单",
	})
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(b.BatchNo, "PB-"), "batch_no must be PB- prefixed")
	require.Equal(t, model.BatchPending, b.Status)
	require.Equal(t, shopID, b.OrgID)
	require.Equal(t, uint64(1), b.OperatorID)
}

// TestProcessingShopListIsolation verifies org-scoped listing + cross-org hiding.
func TestProcessingShopListIsolation(t *testing.T) {
	db := newProcessingShopDB(t)
	_, otherShopID, _ := seedProcessingShopData(t, db)
	svc := newProcessingShopSvc(db)

	// Create a batch for admin 1's shop.
	_, err := svc.AllocateBatch(1, AllocateBatchReq{MaterialType: "PET"})
	require.NoError(t, err)

	// Admin 1 sees exactly 1.
	items, total, err := svc.ListBatches(1, dto.ListQuery{Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, items, 1)

	// A batch physically in the OTHER shop is hidden from admin 1.
	other := &model.ProductionBatch{BatchNo: "PB-OTHER", OrgID: otherShopID, MaterialType: "PET", Status: model.BatchPending}
	require.NoError(t, db.Create(other).Error)

	_, total, err = svc.ListBatches(1, dto.ListQuery{Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Equal(t, int64(1), total, "cross-shop batch must not leak")

	// GetBatch on the other shop's batch -> ErrBatchNotFound (org isolation).
	_, err = svc.GetBatch(1, other.ID)
	require.ErrorIs(t, err, errcode.ErrBatchNotFound)
}

// TestProcessingShopAdvanceStateMachine verifies the forward-only single-step machine
// and the provenance SourceRecord nodes written on each transition.
func TestProcessingShopAdvanceStateMachine(t *testing.T) {
	db := newProcessingShopDB(t)
	seedProcessingShopData(t, db)
	svc := newProcessingShopSvc(db)

	b, err := svc.AllocateBatch(1, AllocateBatchReq{MaterialType: "PET"})
	require.NoError(t, err)

	// PENDING -> PRODUCING -> DONE -> SHIPPED are all valid single forward steps.
	require.NoError(t, svc.AdvanceStatus(1, b.ID, model.BatchProducing, "投产"))
	require.NoError(t, svc.AdvanceStatus(1, b.ID, model.BatchDone, "完工"))
	require.NoError(t, svc.AdvanceStatus(1, b.ID, model.BatchShipped, "发货"))

	// Backward move SHIPPED -> PRODUCING is invalid.
	require.ErrorIs(t, svc.AdvanceStatus(1, b.ID, model.BatchProducing, ""), errcode.ErrBatchInvalidTransition)

	// Skipping a step PENDING -> DONE is invalid.
	b2, err := svc.AllocateBatch(1, AllocateBatchReq{MaterialType: "PET"})
	require.NoError(t, err)
	require.ErrorIs(t, svc.AdvanceStatus(1, b2.ID, model.BatchDone, ""), errcode.ErrBatchInvalidTransition)

	// Each transition appended a provenance node carrying the batch_no.
	var nodeCount int64
	require.NoError(t, db.Model(&model.SourceRecord{}).
		Where("stage_data LIKE ?", "%"+b.BatchNo+"%").Count(&nodeCount).Error)
	require.GreaterOrEqual(t, nodeCount, int64(3), "3 forward transitions => >=3 provenance nodes")
}

// TestProcessingShopRecordOutput verifies dual metering + trace code + DONE state,
// product binding onto the PRODUCED source node, and the invalid re-entry guard.
func TestProcessingShopRecordOutput(t *testing.T) {
	db := newProcessingShopDB(t)
	_, _, srcID := seedProcessingShopData(t, db)
	svc := newProcessingShopSvc(db)

	b, err := svc.AllocateBatch(1, AllocateBatchReq{MaterialType: "PET", SourceRecordID: srcID})
	require.NoError(t, err)

	code, err := svc.RecordOutput(1, b.ID, RecordOutputReq{InputKg: 100, OutputKg: 80, ProductName: "环保颗粒"})
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(code, "TR"), "trace code must be TR-prefixed")

	got, err := repository.NewProductionBatchRepository(db).FindByID(b.ID)
	require.NoError(t, err)
	require.Equal(t, model.BatchDone, got.Status)
	require.Equal(t, 100.0, got.InputKg)
	require.Equal(t, 80.0, got.OutputKg)
	require.Equal(t, code, got.TraceCode)

	// PRODUCED node carries the raw-material product_id (from SourceRecordID).
	var prod model.SourceRecord
	require.NoError(t, db.Where("stage = ?", "PRODUCED").Last(&prod).Error)
	require.Equal(t, uint64(5), prod.ProductID, "product binding from SourceRecord")

	// Re-recording from DONE is invalid.
	_, err = svc.RecordOutput(1, b.ID, RecordOutputReq{InputKg: 1, OutputKg: 1})
	require.ErrorIs(t, err, errcode.ErrBatchInvalidTransition)
}

// TestProcessingShopRecordOutputFromProducing verifies recording is allowed from PRODUCING too.
func TestProcessingShopRecordOutputFromProducing(t *testing.T) {
	db := newProcessingShopDB(t)
	seedProcessingShopData(t, db)
	svc := newProcessingShopSvc(db)

	b, err := svc.AllocateBatch(1, AllocateBatchReq{MaterialType: "PET"})
	require.NoError(t, err)
	require.NoError(t, svc.AdvanceStatus(1, b.ID, model.BatchProducing, "投产"))

	_, err = svc.RecordOutput(1, b.ID, RecordOutputReq{InputKg: 50, OutputKg: 40, ProductName: "颗粒"})
	require.NoError(t, err)

	got, err := repository.NewProductionBatchRepository(db).FindByID(b.ID)
	require.NoError(t, err)
	require.Equal(t, model.BatchDone, got.Status)
	require.Equal(t, 40.0, got.OutputKg)
}

// TestProcessingShopCrossOrgAdvanceHidden verifies a batch in another shop is
// invisible to AdvanceStatus (returns ErrBatchNotFound, never ErrBatchInvalidTransition).
func TestProcessingShopCrossOrgAdvanceHidden(t *testing.T) {
	db := newProcessingShopDB(t)
	_, otherShopID, _ := seedProcessingShopData(t, db)
	svc := newProcessingShopSvc(db)

	other := &model.ProductionBatch{BatchNo: "PB-X", OrgID: otherShopID, MaterialType: "PET", Status: model.BatchPending}
	require.NoError(t, db.Create(other).Error)

	err := svc.AdvanceStatus(1, other.ID, model.BatchProducing, "")
	require.ErrorIs(t, err, errcode.ErrBatchNotFound)
}
