package repository

import (
	"errors"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"

	"gorm.io/gorm"
)

// RefreshTokenRepository persists refresh-token hashes for rotation/reuse
// detection. At most a small number of rows exist per user (one active refresh
// token per device/session in the common case).
type RefreshTokenRepository struct {
	*BaseRepository
}

func NewRefreshTokenRepository(db *gorm.DB) *RefreshTokenRepository {
	return &RefreshTokenRepository{NewBaseRepository(db)}
}

// Store records a new refresh-token hash for a user with its expiry.
func (r *RefreshTokenRepository) Store(userID uint64, tokenHash string, expiresAt time.Time) error {
	rt := &model.RefreshToken{
		UserID:    userID,
		TokenHash: tokenHash,
		ExpiresAt: expiresAt,
	}
	return r.db.Create(rt).Error
}

// GetByUserID returns the most recently issued refresh token for a user.
// Returns errcode.ErrNotFound when the user has no stored refresh token.
func (r *RefreshTokenRepository) GetByUserID(userID uint64) (model.RefreshToken, error) {
	var rt model.RefreshToken
	err := r.db.Where("user_id = ?", userID).Order("created_at DESC").First(&rt).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.RefreshToken{}, errcode.ErrNotFound
		}
		return model.RefreshToken{}, err
	}
	return rt, nil
}

// DeleteByUserID revokes every stored refresh token for a user (logout / reuse
// detection / rotation). A missing row is not an error.
func (r *RefreshTokenRepository) DeleteByUserID(userID uint64) error {
	return r.db.Where("user_id = ?", userID).Delete(&model.RefreshToken{}).Error
}
