package repository

import (
	"time"

	"github.com/plastic-chain/backend/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// TaskShareRepository manages the share-behaviour fact ledger.
type TaskShareRepository struct {
	*BaseRepository
}

func NewTaskShareRepository(db *gorm.DB) *TaskShareRepository {
	return &TaskShareRepository{NewBaseRepository(db)}
}

// Insert records one share. Returns inserted=false (and no error) when this
// user already shared in the same period — the unique index
// (user_id, period_key) is the arbiter, so repeated client reports cannot
// inflate progress.
func (r *TaskShareRepository) Insert(share *model.TaskShare) (bool, error) {
	if share.SharedAt.IsZero() {
		share.SharedAt = time.Now()
	}
	res := r.db.Clauses(clause.OnConflict{DoNothing: true}).Create(share)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// CountForUserInWindow counts share facts in [start, end].
func (r *TaskShareRepository) CountForUserInWindow(userID uint64, start, end time.Time) (int64, error) {
	var n int64
	err := r.db.Model(&model.TaskShare{}).
		Where("user_id = ? AND shared_at >= ? AND shared_at <= ?", userID, start, end).
		Count(&n).Error
	if err != nil {
		return 0, err
	}
	return n, nil
}
