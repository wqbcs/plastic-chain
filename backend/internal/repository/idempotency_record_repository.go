package repository

import (
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"gorm.io/gorm"
)

// IdempotencyRecordRepository handles idempotency record persistence.
type IdempotencyRecordRepository struct {
	*BaseRepository
}

func NewIdempotencyRecordRepository(db *gorm.DB) *IdempotencyRecordRepository {
	return &IdempotencyRecordRepository{NewBaseRepository(db)}
}

// Create inserts an idempotency record.
func (r *IdempotencyRecordRepository) Create(record *model.IdempotencyRecord) error {
	return r.db.Create(record).Error
}

// GetByKey returns the record for the given key or ErrRecordNotFound.
func (r *IdempotencyRecordRepository) GetByKey(key string) (*model.IdempotencyRecord, error) {
	var record model.IdempotencyRecord
	err := r.db.Where("key = ?", key).First(&record).Error
	if err != nil {
		return nil, err
	}
	return &record, nil
}

// DeleteExpired removes records older than the given cutoff.
func (r *IdempotencyRecordRepository) DeleteExpired(cutoff time.Time) (int64, error) {
	result := r.db.Where("expires_at < ?", cutoff).Delete(&model.IdempotencyRecord{})
	return result.RowsAffected, result.Error
}
