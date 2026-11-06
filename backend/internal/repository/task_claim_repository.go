package repository

import (
	"time"

	"github.com/plastic-chain/backend/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// TaskClaimRepository manages the task reward claim ledger.
type TaskClaimRepository struct {
	*BaseRepository
}

func NewTaskClaimRepository(db *gorm.DB) *TaskClaimRepository {
	return &TaskClaimRepository{NewBaseRepository(db)}
}

// InsertTx inserts a claim inside the caller's transaction.
//
// Returns inserted=false (and no error) when the unique key
// (user_id, task_id, period_key) already exists. OnConflict-DoNothing rather
// than "SELECT then INSERT": the check-then-insert pattern loses under
// concurrency, and the database's unique index is the only reliable arbiter.
func (r *TaskClaimRepository) InsertTx(tx *gorm.DB, claim *model.TaskClaim) (bool, error) {
	if claim.ClaimedAt.IsZero() {
		claim.ClaimedAt = time.Now()
	}
	res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(claim)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// ListForUserInPeriods returns every claim the user has in the given period
// keys. The caller maps (task_id, period_key) → claimed.
func (r *TaskClaimRepository) ListForUserInPeriods(userID uint64, periodKeys []string) ([]model.TaskClaim, error) {
	if len(periodKeys) == 0 {
		return nil, nil
	}
	var claims []model.TaskClaim
	err := r.db.Where("user_id = ? AND period_key IN ?", userID, periodKeys).Find(&claims).Error
	if err != nil {
		return nil, err
	}
	return claims, nil
}
