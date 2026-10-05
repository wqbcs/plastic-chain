package model

import (
	"time"

	"github.com/plastic-chain/backend/internal/domain/engagement"
)

// TeamGoal is the operator-set collective team goal (F4). It is the persistence
// form of engagement.TeamGoalSpec (a pure, immutable decision-layer type): the
// spec is stored as the JSON value of a SysConfig row keyed `team:goal`, exactly
// like TeamSeason (Q4 — no dedicated table; the goal is a single operator-
// configured record, not a high-churn entity).
//
// The goal is deliberately BEHAVIOR-based (recycled kg / verified recycles /
// participation %) and multi-tier, so a team earns when the TEAM does rather
// than when one member tops an individual leaderboard (intrinsic motivation,
// anti-gaming). The decision (progress / tier / milestone) is computed by the
// pure engagement.EvaluateTeamGoal on read; this struct owns nothing but the
// immutable spec + its unlocked-tier ledger.
type TeamGoal struct {
	engagement.TeamGoalSpec `json:",inline"`
	// UnlockedTiers records which tier names the team has already cleared, so
	// a subsequent read does not re-fire the same milestone (the "first
	// crossing" rule lives in the pure layer; the ledger lives here).
	UnlockedTiers []string `json:"unlocked_tiers"`
}

// TableName pins the physical table name (a dedicated table is used because
// the unlocked-tier ledger must survive reads and be persisted on first
// crossing — unlike the season, which is config-only).
func (TeamGoal) TableName() string { return "team_goals" }

// GORM hook fields (kept off the inline spec so the pure type stays clean).
type TeamGoalRecord struct {
	TeamGoal
	ID           uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	CreatedAt    time.Time `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt    time.Time `gorm:"autoUpdateTime" json:"updated_at"`
}

// TableName pins the record table.
func (TeamGoalRecord) TableName() string { return "team_goals" }
