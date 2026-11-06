package model

import "time"

// NotificationPreference 是用户对某一类站内通知的订阅开关。
//
// 只有「显式设置过」的组合才落库；没有记录的 (user_id, event_type) 一律视为
// 默认开启。这样新增事件类型不需要给存量用户批量补行。
type NotificationPreference struct {
	ID        uint64    `gorm:"primaryKey" json:"id"`
	UserID    uint64    `gorm:"column:user_id;not null;uniqueIndex:uk_notify_pref_user_event,priority:1" json:"user_id"`
	EventType string    `gorm:"column:event_type;type:varchar(32);not null;uniqueIndex:uk_notify_pref_user_event,priority:2" json:"event_type"`
	// 不给 enabled 设置 DB 默认值：GORM 会把带 default 标签的零值字段从 INSERT
	// 中省略，导致显式写入的 false 被数据库默认值 true 覆盖。
	Enabled   bool      `gorm:"column:enabled;not null" json:"enabled"`
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 固定表名，避免 GORM 复数化规则变化导致迁移与查询不一致。
func (NotificationPreference) TableName() string {
	return "notification_preferences"
}
