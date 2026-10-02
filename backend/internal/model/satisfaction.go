package model

import "time"

// SatisfactionSurvey is a single NPS / CSAT response submitted by a user after
// a meaningful event (recycle verified, competition ended, or a global pulse).
// Scopes: "recycle" | "competition" | "global".
//   - NpsScore  : 0-10 standard NPS score (nullable for CSAT-only submissions).
//   - CsatScore : 1-5 satisfaction score (nullable for NPS-only submissions).
//
// Design references open-source survey platforms (SurveyJS / Formbricks / 小桔
// NPS): standard NPS math + behavioral-trigger scope + 30-day throttle. Scoring
// lives in the service layer (DB-portable, no SQL aggregation functions).
type SatisfactionSurvey struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID    uint64    `gorm:"column:user_id;type:bigint unsigned;not null;index" json:"user_id"`
	Scope     string    `gorm:"column:scope;type:varchar(16);not null;index" json:"scope"`
	NpsScore  *int      `gorm:"column:nps_score;type:tinyint" json:"nps_score"`
	CsatScore *int      `gorm:"column:csat_score;type:tinyint" json:"csat_score"`
	Comment   string    `gorm:"column:comment;type:varchar(512);default:''" json:"comment"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
}

// TableName pins the physical table name.
func (SatisfactionSurvey) TableName() string { return "satisfaction_surveys" }
