package model

import "time"

// Team is the team entity backing the team carbon-reduction leaderboard
// (teams table). Aggregated metrics (carbon / points / member count / tier) are
// NOT stored redundantly here — they are computed on read by
// TeamRepository.TeamAggRows (see docs/R11-team-leaderboard-ARCHITECTURE.md §3.2)
// to avoid any write-path synchronization burden.
type Team struct {
	ID             uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	Name           string    `gorm:"column:name;type:varchar(100);not null" json:"name"`
	Type           string    `gorm:"column:type;type:varchar(16);not null;default:'FREE'" json:"type"`                      // CLASS/DORM/FREE/ORG
	CaptainUserID  uint64    `gorm:"column:captain_user_id;type:bigint unsigned;not null;default:0" json:"captain_user_id"` // redundant O(1) lookup
	OrganizationID *uint64   `gorm:"column:organization_id;type:bigint unsigned;index" json:"organization_id"`              // SP-3 联赛层级：可空，NULL => 未分组（Q1）
	InviteCode     string    `gorm:"column:invite_code;type:varchar(32);uniqueIndex" json:"invite_code"`
	AvatarURL      *string   `gorm:"column:avatar_url;type:varchar(255)" json:"avatar_url"`                  // nullable; frontend color-block fallback (Q7)
	Status         string    `gorm:"column:status;type:varchar(16);not null;default:'ACTIVE'" json:"status"` // ACTIVE/INACTIVE
	CreatedAt      time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt      time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName pins the physical table name.
func (Team) TableName() string { return "teams" }

// TeamMember is the membership join table (team_members). The user_id unique
// index enforces one-team-per-user at the DB layer (Q1/Q6). Role redundantly
// marks the captain; Team.CaptainUserID is the O(1) direct lookup.
type TeamMember struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	TeamID    uint64    `gorm:"column:team_id;type:bigint unsigned;not null;index" json:"team_id"`
	UserID    uint64    `gorm:"column:user_id;type:bigint unsigned;not null;uniqueIndex" json:"user_id"`
	Role      string    `gorm:"column:role;type:varchar(16);not null;default:'member'" json:"role"` // captain/member
	JoinedAt  time.Time `gorm:"column:joined_at;autoCreateTime" json:"joined_at"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName pins the physical table name.
func (TeamMember) TableName() string { return "team_members" }

// TeamSeason is the currently-active season, persisted as the JSON value of the
// SysConfig row keyed `team:season` (no dedicated table; Q4).
type TeamSeason struct {
	Name    string    `json:"name"`
	StartAt time.Time `json:"start_at"`
	EndAt   time.Time `json:"end_at"`
	Metric  string    `json:"metric"` // carbon/points
}
