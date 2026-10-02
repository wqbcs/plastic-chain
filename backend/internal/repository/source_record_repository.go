package repository

import (
	"errors"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"

	"gorm.io/gorm"
)

// SourceRecordRepository handles traceability data access
type SourceRecordRepository struct {
	*BaseRepository
}

func NewSourceRecordRepository(db *gorm.DB) *SourceRecordRepository {
	return &SourceRecordRepository{NewBaseRepository(db)}
}

// Create creates a new source record
func (r *SourceRecordRepository) Create(record *model.SourceRecord) error {
	record.CreatedAt = time.Now()
	return r.db.Create(record).Error
}

// FindByID returns the source record with the given primary key, or
// errcode.ErrNotFound.
func (r *SourceRecordRepository) FindByID(id uint64) (*model.SourceRecord, error) {
	var rec model.SourceRecord
	if err := r.db.First(&rec, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &rec, nil
}

// ListByProductID retrieves all records for a product's lifecycle
func (r *SourceRecordRepository) ListByProductID(productID uint64) ([]model.SourceRecord, error) {
	var records []model.SourceRecord
	err := r.db.Where("product_id = ?", productID).Order("created_at ASC").Find(&records).Error
	return records, err
}
