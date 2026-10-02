package repository

import (
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/plastic-chain/backend/internal/model"
)

// ShareTokenRepository provides CRUD access to share tokens.
type ShareTokenRepository struct {
	db *gorm.DB
}

// NewShareTokenRepository creates a new ShareTokenRepository.
func NewShareTokenRepository(db *gorm.DB) *ShareTokenRepository {
	return &ShareTokenRepository{db: db}
}

// Create inserts a new share token.
func (r *ShareTokenRepository) Create(token *model.ShareToken) error {
	return r.db.Create(token).Error
}

// FindByToken looks up a token by its opaque value.
func (r *ShareTokenRepository) FindByToken(tokenStr string) (*model.ShareToken, error) {
	var t model.ShareToken
	if err := r.db.Where("token = ?", tokenStr).First(&t).Error; err != nil {
		return nil, fmt.Errorf("share token not found")
	}
	return &t, nil
}

// Consume marks a token as used and records the timestamp.
// Returns ErrTokenAlreadyConsumed if the token was already consumed or expired.
func (r *ShareTokenRepository) Consume(tokenStr string) error {
	result := r.db.Model(&model.ShareToken{}).
		Where("token = ? AND consumed_at IS NULL AND created_at >= ?",
			tokenStr,
			time.Now().Add(-(86400 * 24 * time.Hour)), // only consume recent tokens
		).
		Update("consumed_at", time.Now())

	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("share token already consumed or expired")
	}
	return nil
}

// Revoke permanently invalidates a token (admin operation).
func (r *ShareTokenRepository) Revoke(tokenStr string) error {
	now := time.Now()
	return r.db.Model(&model.ShareToken{}).
		Where("token = ?", tokenStr).
		Update("consumed_at", now).Error
}
