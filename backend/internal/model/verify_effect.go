package model

import "time"

// VerifyEffect records the idempotent, replay-able side effects of a verified
// recycling order (points, stock, carbon). Each order can have at most one row
// per effect type; the row carries the current status and an error snapshot so
// an admin can inspect and replay failed effects without risking double-credit.
//
// This table exists because VerifyOrder's three derivative writes (points
// AddEarn, stock AdjustStockKg, carbon CreditReduction) are individually
// atomic — but a transient failure on any one of them would permanently lose
// that effect while the order stays VERIFIED. S9 taught us that silently
// losing a counted effect is worse than a failing write; the ledger here
// lets the platform detect and repair the gap later.
type VerifyEffect struct {
	ID         uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	OrderID    uint64    `gorm:"column:order_id;type:bigint unsigned;not null;uniqueIndex:uk_verify_effect_order_type" json:"order_id"`
	UserID     uint64    `gorm:"column:user_id;type:bigint unsigned;not null;index" json:"user_id"`
	EffectType string    `gorm:"column:effect_type;type:varchar(32);not null;uniqueIndex:uk_verify_effect_order_type" json:"effect_type"` // POINTS / STOCK / CARBON
	AmountKg   float64   `gorm:"column:amount_kg;type:decimal(10,2);not null;default:0" json:"amount_kg"`     // weight for STOCK, carbon score for CARBON, unused for POINTS
	AmountPts  int       `gorm:"column:amount_pts;type:int;not null;default:0" json:"amount_pts"`             // points for POINTS, unused otherwise
	Status     string    `gorm:"column:status;type:varchar(16);not null;default:'PENDING'" json:"status"`    // PENDING / SUCCESS / FAILED
	LastError  string    `gorm:"column:last_error;type:text" json:"last_error"`
	Attempts   int       `gorm:"column:attempts;type:int;not null;default:0" json:"attempts"`
	CreatedAt  time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt  time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

func (VerifyEffect) TableName() string { return "verify_effects" }

// VerifyEffectType constants for the effect_type column.
const (
	VerifyEffectPoints = "POINTS"
	VerifyEffectStock  = "STOCK"
	VerifyEffectCarbon = "CARBON"
)

// VerifyEffectStatus constants for the status column.
const (
	VerifyEffectPending = "PENDING"
	VerifyEffectSuccess = "SUCCESS"
	VerifyEffectFailed  = "FAILED"
)
