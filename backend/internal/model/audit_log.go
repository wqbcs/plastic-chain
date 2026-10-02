package model

import "time"

// AuditLog records admin write operations for OP-5 audit trail.
type AuditLog struct {
	ID        uint64 `gorm:"primaryKey;autoIncrement" json:"id"`
	ActorType string `gorm:"column:actor_type;type:varchar(32);not null;index" json:"actor_type"`
	// ActorID is indexed because S6 (育人成效数据页) aggregates a core-team
	// member's real operational footprint by actor. Without the index that
	// aggregation degrades into a full scan of an append-only audit table.
	ActorID    uint64    `gorm:"column:actor_id;type:bigint;not null;default:0;index" json:"actor_id"`
	Action     string    `gorm:"column:action;type:varchar(128);not null;index" json:"action"`
	Resource   string    `gorm:"column:resource;type:varchar(128);not null;index" json:"resource"`
	ResourceID uint64    `gorm:"column:resource_id;type:bigint;not null;default:0" json:"resource_id"`
	Before     string    `gorm:"column:before;type:text" json:"before"`
	After      string    `gorm:"column:after;type:text" json:"after"`
	IP         string    `gorm:"column:ip;type:varchar(64)" json:"ip"`
	TraceID    string    `gorm:"column:trace_id;type:varchar(64)" json:"trace_id"`
	CreatedAt  time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt  time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

func (AuditLog) TableName() string { return "audit_logs" }
