package model

import "time"

// Notification is an in-app message persisted for a single user. It backs the
// FE-3 notification center: deposit_success / points_credited / rank_changed /
// contest_start / verify_pass are the event types the system emits. Offline
// users receive it on next pull (GET /notifications); online users also get a
// realtime WebSocket push via user:{id}.
type Notification struct {
	ID        uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID    uint64     `gorm:"column:user_id;type:bigint unsigned;not null;index" json:"user_id"`
	EventType string     `gorm:"column:event_type;type:varchar(32);not null" json:"event_type"`
	Title     string     `gorm:"column:title;type:varchar(128);not null" json:"title"`
	Body      string     `gorm:"column:body;type:varchar(512);not null;default:''" json:"body"`
	RefType   string     `gorm:"column:ref_type;type:varchar(32);default:''" json:"ref_type"`
	RefID     uint64     `gorm:"column:ref_id;type:bigint unsigned;default:0" json:"ref_id"`
	IsRead    bool       `gorm:"column:is_read;type:boolean;default:false" json:"is_read"`
	ReadAt    *time.Time `gorm:"column:read_at" json:"read_at"`
	CreatedAt time.Time  `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt time.Time  `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName pins the physical table name.
func (Notification) TableName() string { return "notifications" }
