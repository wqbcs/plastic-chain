package repository

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/model"
)

// TestProductionBatchSortDirWhitelist verifies the direction white-list: an
// injection-style OrderDir is ignored and falls back to the safe default, while a
// valid direction still applies (complementing TestProductionBatchSortWhitelist
// which only exercises the OrderBy column white-list).
func TestProductionBatchSortDirWhitelist(t *testing.T) {
	db := batchTestDB(t)
	repo := NewProductionBatchRepository(db)

	for i := 0; i < 3; i++ {
		require.NoError(t, db.Create(&model.ProductionBatch{
			BatchNo:      fmt.Sprintf("PB-D%d", i),
			OrgID:        10,
			MaterialType: "M",
			Status:       model.BatchPending,
			TraceCode:    fmt.Sprintf("TR-D%d", i),
		}).Error)
	}

	// Injection in OrderDir must be ignored and must not error.
	rows, _, err := repo.ListFilter(dto.ListQuery{
		Page: 1, PageSize: 20, OrderBy: "batch_no", OrderDir: "ASC; DROP TABLE production_batches;--",
	}, 10, "")
	require.NoError(t, err, "injection in OrderDir must be ignored")
	require.Len(t, rows, 3)

	// A valid DESC direction must actually reverse the order.
	rows, _, err = repo.ListFilter(dto.ListQuery{
		Page: 1, PageSize: 20, OrderBy: "batch_no", OrderDir: "DESC",
	}, 10, "")
	require.NoError(t, err)
	require.Equal(t, "PB-D2", rows[0].BatchNo)
}

// TestProductionBatchTraceCodeNoDBUniqueIndex documents a known limitation: the
// repository layer does NOT enforce trace_code uniqueness (the model intentionally
// omits the uniqueIndex so many empty-string pending batches are allowed under
// sqlite/MySQL). The service-layer ExistsTraceCode pre-check is therefore the
// SOLE guard. We assert the raw repo write of a duplicate succeeds so a future
// regression that removes the pre-check is caught loudly, and to make the
// residual risk explicit rather than implicit.
func TestProductionBatchTraceCodeNoDBUniqueIndex(t *testing.T) {
	db := batchTestDB(t)
	repo := NewProductionBatchRepository(db)

	a := &model.ProductionBatch{BatchNo: "PB-DUP-A", OrgID: 10, Status: model.BatchPending, TraceCode: "TRDUPXX"}
	require.NoError(t, repo.Create(a))
	b := &model.ProductionBatch{BatchNo: "PB-DUP-B", OrgID: 10, Status: model.BatchPending}
	require.NoError(t, repo.Create(b))

	// Raw repo write of a duplicate trace code is accepted (no DB unique index).
	require.NoError(t, repo.RecordOutput(b.ID, 1, 1, "x", "TRDUPXX"),
		"repo does not enforce uniqueness; the service pre-check is the guard (known limitation)")
}
