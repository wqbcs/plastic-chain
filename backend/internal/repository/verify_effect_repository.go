package repository

import (
	"errors"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"

	"gorm.io/gorm"
)

// VerifyEffectRepository handles the idempotent effect ledger for verified
// recycling orders. Each (order_id, effect_type) pair is unique; the status
// column drives replay logic: PENDING rows are attempted, SUCCESS rows are
// skipped, FAILED rows can be retried by an admin endpoint.
type VerifyEffectRepository struct {
	*BaseRepository
}

func NewVerifyEffectRepository(db *gorm.DB) *VerifyEffectRepository {
	return &VerifyEffectRepository{NewBaseRepository(db)}
}

// CreateOrIgnoreUpsert creates a new effect row or updates an existing one
// when the order already has a row for the same effect type. It returns
// ErrDuplicate when the row already exists with SUCCESS status (idempotent
// safe: replaying a success is a no-op).
func (r *VerifyEffectRepository) CreateOrIgnoreUpsert(effect *model.VerifyEffect) error {
	var existing model.VerifyEffect
	err := r.db.Where("order_id = ? AND effect_type = ?", effect.OrderID, effect.EffectType).
		First(&existing).Error
	if err == nil {
		// Row already exists — if it's already succeeded, this is a safe no-op.
		if existing.Status == model.VerifyEffectSuccess {
			return nil
		}
		// Otherwise update the existing row with new attempt info.
		return r.db.Model(&existing).Updates(map[string]interface{}{
			"amount_kg":    effect.AmountKg,
			"amount_pts":   effect.AmountPts,
			"status":       effect.Status,
			"last_error":   effect.LastError,
			"attempts":     effect.Attempts,
			"updated_at":   time.Now(),
		}).Error
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	effect.CreatedAt = time.Now()
	effect.UpdatedAt = time.Now()
	return r.db.Create(effect).Error
}

// GetByOrderType returns the effect row for a given order and effect type.
func (r *VerifyEffectRepository) GetByOrderType(orderID uint64, effectType string) (*model.VerifyEffect, error) {
	var effect model.VerifyEffect
	err := r.db.Where("order_id = ? AND effect_type = ?", orderID, effectType).First(&effect).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &effect, nil
}

// MarkSuccess marks an effect as successfully applied.
func (r *VerifyEffectRepository) MarkSuccess(orderID uint64, effectType string) error {
	return r.db.Model(&model.VerifyEffect{}).
		Where("order_id = ? AND effect_type = ?", orderID, effectType).
		Updates(map[string]interface{}{
			"status":     model.VerifyEffectSuccess,
			"last_error": "",
			"attempts":   gorm.Expr("attempts + 1"),
			"updated_at": time.Now(),
		}).Error
}

// MarkFailed records a failure with an error snapshot and increments attempts.
func (r *VerifyEffectRepository) MarkFailed(orderID uint64, effectType string, errMsg string) error {
	return r.db.Model(&model.VerifyEffect{}).
		Where("order_id = ? AND effect_type = ?", orderID, effectType).
		Updates(map[string]interface{}{
			"status":     model.VerifyEffectFailed,
			"last_error": errMsg,
			"attempts":   gorm.Expr("attempts + 1"),
			"updated_at": time.Now(),
		}).Error
}

// ListPending returns all effect rows still in PENDING status, for replay.
func (r *VerifyEffectRepository) ListPending(limit int) ([]model.VerifyEffect, error) {
	var effects []model.VerifyEffect
	err := r.db.Where("status = ?", model.VerifyEffectPending).
		Order("created_at ASC").
		Limit(limit).
		Find(&effects).Error
	return effects, err
}

// CountByStatus returns the count of effects grouped by status for an order.
func (r *VerifyEffectRepository) CountByStatus(orderID uint64) (success, failed int64, err error) {
	r.db.Model(&model.VerifyEffect{}).Where("order_id = ? AND status = ?", orderID, model.VerifyEffectSuccess).Count(&success)
	r.db.Model(&model.VerifyEffect{}).Where("order_id = ? AND status = ?", orderID, model.VerifyEffectFailed).Count(&failed)
	return success, failed, nil
}
