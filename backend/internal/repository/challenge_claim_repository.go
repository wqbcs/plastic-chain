package repository

import (
	"time"

	"github.com/plastic-chain/backend/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ChallengeClaimRepository manages the challenge reward ledger.
type ChallengeClaimRepository struct {
	*BaseRepository
}

func NewChallengeClaimRepository(db *gorm.DB) *ChallengeClaimRepository {
	return &ChallengeClaimRepository{NewBaseRepository(db)}
}

// InsertTx inserts a claim inside the caller's transaction.
//
// Returns inserted=false (and no error) when (user_id, challenge_id) already
// exists. OnConflict-DoNothing rather than "SELECT then INSERT": the
// check-then-insert pattern loses under concurrency and would pay the reward
// twice, while the unique index is the only reliable arbiter.
func (r *ChallengeClaimRepository) InsertTx(tx *gorm.DB, claim *model.ChallengeClaim) (bool, error) {
	if claim.ClaimedAt.IsZero() {
		claim.ClaimedAt = time.Now()
	}
	res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(claim)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// GetForUser returns the claim row for one user/challenge pair, or nil.
func (r *ChallengeClaimRepository) GetForUser(userID, challengeID uint64) (*model.ChallengeClaim, error) {
	var claim model.ChallengeClaim
	err := r.db.Where("user_id = ? AND challenge_id = ?", userID, challengeID).First(&claim).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &claim, nil
}
