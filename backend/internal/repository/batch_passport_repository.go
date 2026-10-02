package repository

import (
	"errors"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"

	"gorm.io/gorm"
)

// BatchPassportRepository owns BatchPassport persistence (F-A · EU DPP).
type BatchPassportRepository struct {
	*BaseRepository
}

// NewBatchPassportRepository builds a BatchPassportRepository.
func NewBatchPassportRepository(db *gorm.DB) *BatchPassportRepository {
	return &BatchPassportRepository{NewBaseRepository(db)}
}

// Create persists a new passport for a PENDING batch.
func (r *BatchPassportRepository) Create(p *model.BatchPassport) error {
	return r.db.Create(p).Error
}

// FindByBatchNo returns the passport for the given batch_no, or errcode.ErrNotFound.
func (r *BatchPassportRepository) FindByBatchNo(batchNo string) (*model.BatchPassport, error) {
	var p model.BatchPassport
	if err := r.db.Where("batch_no = ?", batchNo).First(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

// ExistsByBatchNo reports whether a passport row already exists for the batch.
func (r *BatchPassportRepository) ExistsByBatchNo(batchNo string) (bool, error) {
	var count int64
	err := r.db.Model(&model.BatchPassport{}).Where("batch_no = ?", batchNo).Count(&count).Error
	return count > 0, err
}

// Update writes arbitrary field updates to the passport row.
func (r *BatchPassportRepository) Update(batchNo string, updates map[string]interface{}) error {
	return r.db.Model(&model.BatchPassport{}).
		Where("batch_no = ?", batchNo).
		Updates(updates).Error
}

// ListByOrg returns all passports scoped to a single processing-shop org,
// ordered by id DESC (stable across same-second inserts).
func (r *BatchPassportRepository) ListByOrg(orgID uint64) ([]model.BatchPassport, error) {
	var out []model.BatchPassport
	err := r.db.Where("org_id = ?", orgID).
		Order("id DESC").
		Find(&out).Error
	return out, err
}

// FindByProductID returns the latest (highest id) passport for the given GTIN
// product_id (EN 18219), limited to DONE/SHIPPED rows. Returns errcode.ErrNotFound
// when no matching passport exists — this is a query result, not a DB error.
func (r *BatchPassportRepository) FindByProductID(productID string) (*model.BatchPassport, error) {
	if productID == "" {
		return nil, errcode.ErrNotFound
	}
	var p model.BatchPassport
	if err := r.db.Where("product_id = ? AND status IN (?, ?)", productID, model.PassportDone, model.PassportShipped).
		Order("id DESC").
		First(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

// SearchDonePassports returns a paginated cursor-based list of DONE/SHIPPED
// passports matching the optional filters. This implements EN 18222 §5.3
// (ReadDPPIdsByProductIds / searchability) with cursor pagination.
//
// cursor is the id of the last returned row (0 for first page).
// limit is capped at 100 (EN 18222 recommends reasonable page sizes).
// Returns (passports, nextCursor, total) — nextCursor=0 means no more pages.
func (r *BatchPassportRepository) SearchDonePassports(
	orgID, lastID uint64, limit int,
) ([]model.BatchPassport, uint64, int64, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	var total int64
	query := r.db.Model(&model.BatchPassport{}).
		Where("status IN (?, ?)", model.PassportDone, model.PassportShipped)
	if orgID > 0 {
		query = query.Where("org_id = ?", orgID)
	}
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, 0, err
	}
	q := query.Where("id > ?", lastID).
		Order("id ASC").
		Limit(limit)
	var out []model.BatchPassport
	if err := q.Find(&out).Error; err != nil {
		return nil, 0, 0, err
	}
	var nextCursor uint64
	if len(out) > 0 {
		nextCursor = out[len(out)-1].ID
	}
	return out, nextCursor, total, nil
}

// RegisterInEURegistry writes the EU DPP registry assignment ID returned by
// the EC registry after a successful PostNewDPPToRegistry call (EN 18222 §5.7).
func (r *BatchPassportRepository) RegisterInEURegistry(batchNo, registryID string) error {
	return r.db.Model(&model.BatchPassport{}).
		Where("batch_no = ?", batchNo).
		Update("registry_id", registryID).Error
}

// CountRegistered returns the number of passports with a non-empty registry_id
// (successfully registered in the EU DPP registry per EN 18222 §5.7).
func (r *BatchPassportRepository) CountRegistered() (int64, error) {
	var count int64
	err := r.db.Model(&model.BatchPassport{}).Where("registry_id != ''").Count(&count).Error
	return count, err
}

// CountByStatus returns the number of passports matching the given status.
func (r *BatchPassportRepository) CountByStatus(status string) (int64, error) {
	var count int64
	err := r.db.Model(&model.BatchPassport{}).Where("status = ?", status).Count(&count).Error
	return count, err
}
