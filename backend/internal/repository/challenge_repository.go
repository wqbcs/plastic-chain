package repository

import (
	"errors"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"

	"gorm.io/gorm"
)

// ChallengeRepository manages time-boxed recycling/carbon challenges.
type ChallengeRepository struct {
	*BaseRepository
}

func NewChallengeRepository(db *gorm.DB) *ChallengeRepository {
	return &ChallengeRepository{NewBaseRepository(db)}
}

// ListActive returns all currently ACTIVE challenges ordered by start time.
func (r *ChallengeRepository) ListActive() ([]model.Challenge, error) {
	var challenges []model.Challenge
	err := r.db.Where("status = ?", "ACTIVE").Order("start_at ASC").Find(&challenges).Error
	return challenges, err
}

// GetByID returns a single challenge by primary key.
func (r *ChallengeRepository) GetByID(id uint64) (*model.Challenge, error) {
	var c model.Challenge
	err := r.db.First(&c, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &c, nil
}

// SeedIfEmpty inserts a couple of example challenges only when the table is
// empty, so it is safe to call on every startup (idempotent).
func (r *ChallengeRepository) SeedIfEmpty() error {
	var count int64
	if err := r.db.Model(&model.Challenge{}).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	now := time.Now()
	examples := []model.Challenge{
		{
			Title:        "首月碳减排挑战",
			Description:  "挑战期间累计碳减排达到 50 kg，即可获得 200 积分奖励。",
			Metric:       "carbon",
			Target:       50,
			RewardPoints: 200,
			StartAt:      now,
			EndAt:        now.AddDate(0, 1, 0),
			Status:       "ACTIVE",
			CreatedAt:    now,
			UpdatedAt:    now,
		},
		{
			Title:        "积分冲刺挑战",
			Description:  "挑战期间累计获得 500 积分，即可获得 100 积分奖励。",
			Metric:       "points",
			Target:       500,
			RewardPoints: 100,
			StartAt:      now,
			EndAt:        now.AddDate(0, 1, 0),
			Status:       "ACTIVE",
			CreatedAt:    now,
			UpdatedAt:    now,
		},
	}
	return r.db.Create(&examples).Error
}
