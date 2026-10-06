package model

import (
	"encoding/json"
	"time"
)

// TeamGoalRecord persists the F4 team-goal's UNLOCKED-TIER LEDGER only.
//
// The immutable goal spec (engagement.TeamGoalSpec) is NOT stored here: it
// lives in the SysConfig row keyed `team:goal` (a single operator-configured
// record, like TeamSeason — Q4). Storing the spec inline would mean GORM has
// to map []GoalTier (no Valuer/Scanner) and breaks AutoMigrate. So this
// record owns only what must survive reads: the set of tier names the team
// has already cleared, keyed by the goal's identity.
//
// The "first crossing" rule (report a milestone ONLY when a threshold is
// newly cleared) lives in the pure layer (engagement.EvaluateTeamGoal); this
// table is the durable ledger that makes that rule idempotent across reads.
//
// UnlockedTiersJSON follows the F6 ProductBOM / F3 CredentialEvent
// precedent: a []string serialized to a TEXT column, read whole.
type TeamGoalRecord struct {
	// GoalID is the goal's identity (engagement.TeamGoalSpec.ID). One ledger
	// per goal; a goal can be replaced by creating a new one (new ID) — the
	// old ledger stays intact (no cross-contamination).
	GoalID string `gorm:"column:goal_id;primaryKey" json:"goal_id"`
	// UnlockedTiersJSON holds the JSON-serialized []string of cleared tiers.
	UnlockedTiersJSON string `gorm:"column:unlocked_tiers;type:text" json:"-"`
	CreatedAt          time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt          time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName pins the physical table.
func (TeamGoalRecord) TableName() string { return "team_goals" }

// SetUnlockedTiers serializes the cleared-tier list into the JSON column.
// Empty -> "[]" so the column is always valid JSON.
func (g *TeamGoalRecord) SetUnlockedTiers(tiers []string) error {
	if len(tiers) == 0 {
		g.UnlockedTiersJSON = "[]"
		return nil
	}
	data, err := json.Marshal(tiers)
	if err != nil {
		return err
	}
	g.UnlockedTiersJSON = string(data)
	return nil
}

// UnlockedTiers deserializes the JSON column. Empty -> empty slice;
// malformed -> error (the caller surfaces it; the goal must never block the
// team page, so callers treat the error as "no ledger" and fall back).
func (g *TeamGoalRecord) UnlockedTiers() ([]string, error) {
	if g.UnlockedTiersJSON == "" {
		return []string{}, nil
	}
	var tiers []string
	if err := json.Unmarshal([]byte(g.UnlockedTiersJSON), &tiers); err != nil {
		return nil, err
	}
	if tiers == nil {
		tiers = []string{}
	}
	return tiers, nil
}
