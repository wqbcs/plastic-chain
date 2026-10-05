package repository

import (
	"github.com/plastic-chain/backend/internal/model"
	"gorm.io/gorm"
)

// CredentialEventRepository persists proof-of-action credential events — the
// "可信任" evidence trail behind a recycling 履历. The decision math (quorum,
// contradiction, anti-cheat clamp) lives in the pure domain/credential package;
// this repository only handles persistence and the row<->domain mapping.
type CredentialEventRepository struct {
	*BaseRepository
}

func NewCredentialEventRepository(db *gorm.DB) *CredentialEventRepository {
	return &CredentialEventRepository{NewBaseRepository(db)}
}

// Create records a credential event on the 履历. An event is a 1:N append per
// order (each verification attempt is its own auditable credential), so this is
// a plain insert, not an upsert.
func (r *CredentialEventRepository) Create(ev *model.CredentialEvent) error {
	return r.db.Create(ev).Error
}

// ForOrder returns every credential event recorded against a recycling order,
// newest last. Empty slice (not nil) when none exist so the 履历 reader can
// render "no proof captured" without a special case.
func (r *CredentialEventRepository) ForOrder(orderID uint64) ([]model.CredentialEvent, error) {
	var events []model.CredentialEvent
	if err := r.db.Where("order_id = ?", orderID).Order("id asc").Find(&events).Error; err != nil {
		return nil, err
	}
	return events, nil
}

// ForUser returns the user's credential history across orders, newest first,
// for the 履历 timeline.
func (r *CredentialEventRepository) ForUser(userID uint64, limit int) ([]model.CredentialEvent, error) {
	if limit <= 0 {
		limit = 50
	}
	var events []model.CredentialEvent
	if err := r.db.Where("user_id = ?", userID).Order("id desc").Limit(limit).Find(&events).Error; err != nil {
		return nil, err
	}
	return events, nil
}
