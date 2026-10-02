package model

import "time"

// IdempotencyRecord stores the response snapshot for OP-6 idempotency.
type IdempotencyRecord struct {
	ID               uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	Key              string    `gorm:"column:key;type:varchar(128);not null;uniqueIndex" json:"key"`
	Endpoint         string    `gorm:"column:endpoint;type:varchar(255);not null;index" json:"endpoint"`
	UserID           uint64    `gorm:"column:user_id;type:bigint;not null;default:0" json:"user_id"`
	ResponseSnapshot string    `gorm:"column:response_snapshot;type:text;not null" json:"response_snapshot"`
	StatusCode       int       `gorm:"column:status_code;type:int;not null" json:"status_code"`
	ExpiresAt        time.Time `gorm:"column:expires_at;type:datetime;not null;index" json:"expires_at"`
	CreatedAt        time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt        time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

func (IdempotencyRecord) TableName() string { return "idempotency_records" }
