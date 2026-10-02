package repository

import (
	"errors"
	"time"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"

	"gorm.io/gorm"
)

// ProductionBatchRepository owns ProductionBatch persistence (R12 第三波 FE-2).
type ProductionBatchRepository struct {
	*BaseRepository
}

// NewProductionBatchRepository builds a ProductionBatchRepository.
func NewProductionBatchRepository(db *gorm.DB) *ProductionBatchRepository {
	return &ProductionBatchRepository{NewBaseRepository(db)}
}

// Create persists a new production batch.
func (r *ProductionBatchRepository) Create(b *model.ProductionBatch) error {
	now := time.Now()
	if b.CreatedAt.IsZero() {
		b.CreatedAt = now
	}
	b.UpdatedAt = now
	return r.db.Create(b).Error
}

// FindByID returns the batch with the given primary key, or errcode.ErrBatchNotFound.
func (r *ProductionBatchRepository) FindByID(id uint64) (*model.ProductionBatch, error) {
	var b model.ProductionBatch
	if err := r.db.First(&b, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrBatchNotFound
		}
		return nil, err
	}
	return &b, nil
}

// ListFilter returns paginated batches scoped to a single processing-shop org
// (data isolation), with optional status / keyword filters and white-list sort.
// orgID is mandatory: passing 0 yields an empty result set (never leaks across shops).
func (r *ProductionBatchRepository) ListFilter(q dto.ListQuery, orgID uint64, status string) ([]model.ProductionBatch, int64, error) {
	var batches []model.ProductionBatch
	var total int64

	if orgID == 0 {
		return batches, 0, nil
	}

	scoped := r.db.Model(&model.ProductionBatch{}).Where("org_id = ?", orgID)
	if status != "" {
		scoped = scoped.Where("status = ?", status)
	}
	if q.Keyword != "" {
		kw := "%" + q.Keyword + "%"
		scoped = scoped.Where("batch_no LIKE ? OR material_type LIKE ? OR product_name LIKE ?", kw, kw, kw)
	}

	if err := scoped.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := Apply(scoped, q, batchAllowedSort, "created_at", "DESC").Find(&batches).Error; err != nil {
		return nil, 0, err
	}
	return batches, total, nil
}

// AdvanceStatus moves a batch to `to`, recording the operator and bumping
// updated_at. Callers must validate the transition beforehand (service layer).
func (r *ProductionBatchRepository) AdvanceStatus(id uint64, to string, operatorID uint64) error {
	return r.db.Model(&model.ProductionBatch{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"status":      to,
			"operator_id": operatorID,
			"updated_at":  time.Now(),
		}).Error
}

// RecordOutput writes the dual metering (input/output kg), product name and the
// generated trace code, and drives the batch to DONE.
func (r *ProductionBatchRepository) RecordOutput(id uint64, inputKg, outputKg float64, name, traceCode string) error {
	return r.db.Model(&model.ProductionBatch{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"input_kg":     inputKg,
			"output_kg":    outputKg,
			"product_name": name,
			"trace_code":   traceCode,
			"status":       model.BatchDone,
			"updated_at":   time.Now(),
		}).Error
}

// ExistsTraceCode reports whether a finished-good trace code is already in use
// (the unique index guards writes; this pre-check avoids DB-error parsing).
func (r *ProductionBatchRepository) ExistsTraceCode(code string) (bool, error) {
	var count int64
	err := r.db.Model(&model.ProductionBatch{}).Where("trace_code = ?", code).Count(&count).Error
	return count > 0, err
}

// batchAllowedSort is the white-list of sortable ProductionBatch columns.
var batchAllowedSort = map[string]string{
	"created_at": "created_at",
	"updated_at": "updated_at",
	"status":     "status",
	"batch_no":   "batch_no",
	"id":         "id",
}
