package repository

import (
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"gorm.io/gorm"
)

// SatisfactionRepository persists NPS / CSAT survey responses (R13 P1 UX-4).
type SatisfactionRepository struct {
	*BaseRepository
}

func NewSatisfactionRepository(db *gorm.DB) *SatisfactionRepository {
	return &SatisfactionRepository{NewBaseRepository(db)}
}

// Create persists a single survey row.
func (r *SatisfactionRepository) Create(s *model.SatisfactionSurvey) error {
	return r.db.Create(s).Error
}

// ListByScope returns all surveys for a scope, oldest first. Aggregation order
// is independent; the full slice is returned so the service can compute metrics
// in pure Go (no DB-specific aggregation functions — keeps MySQL/sqlite parity).
func (r *SatisfactionRepository) ListByScope(scope string) ([]model.SatisfactionSurvey, error) {
	var list []model.SatisfactionSurvey
	err := r.db.Where("scope = ?", scope).Order("created_at ASC").Find(&list).Error
	return list, err
}

// CountByUserSince returns the number of submissions by userID at or after the
// given time. Used for the 30-day throttle (mirrors 小桔 NPS "30天内不再显示").
func (r *SatisfactionRepository) CountByUserSince(userID uint64, since time.Time) (int64, error) {
	var count int64
	err := r.db.Model(&model.SatisfactionSurvey{}).
		Where("user_id = ? AND created_at >= ?", userID, since).
		Count(&count).Error
	return count, err
}
