package model

import (
	"encoding/json"
	"time"
)

// CredentialEvidenceRow is the persisted, JSON-serialized form of a single
// proof-of-action witness. It mirrors domain/credential.Evidence field-for-field
// but lives in the model layer so the persistence package does not depend on the
// domain package. Layering: model is below repository; domain/credential is pure
// and must stay import-free of either.
type CredentialEvidenceRow struct {
	Kind             string  `json:"kind"`
	OK               bool    `json:"ok"`
	Weight           float64 `json:"weight"`
	ObservedMaterial string  `json:"observed_material,omitempty"`
	Note             string  `json:"note,omitempty"`
}

// CredentialEvent is one proof-of-action credential that landed on a user's
// 履历 (the "可信任" value lever). It records WHY a recycling action was
// VERIFIED / PENDING_REVIEW / REJECTED and HOW MANY independent witnesses
// corroborated it — the anti-trust-collapse evidence trail that a bare "you
// earned N points" can never provide.
//
// Design follows the F6 ProductBOM precedent: the evidence set is stored as a
// JSON document column (always read whole, a verifiable dossier, not a
// relational set), while the decision + released points + observed material are
// top-level indexed columns so the 履历 can be queried/audited without parsing.
type CredentialEvent struct {
	ID          uint64 `gorm:"primaryKey;autoIncrement" json:"id"`
	OrderID     uint64 `gorm:"column:order_id;type:bigint unsigned;not null;index" json:"order_id"`
	UserID      uint64 `gorm:"column:user_id;type:bigint unsigned;not null;index" json:"user_id"`
	Action      string `gorm:"column:action;type:varchar(32);not null;default:''" json:"action"`
	// Decision is the domain/credential.Decision value as a string
	// (VERIFIED / PENDING_REVIEW / REJECTED).
	Decision string `gorm:"column:decision;type:varchar(16);not null;index" json:"decision"`
	// ReleasedXP is the points actually released (0 unless VERIFIED & not in
	// cooldown) — the auditable payout.
	ReleasedXP int `gorm:"column:released_xp;type:int;not null;default:0" json:"released_xp"`
	// ClaimedMaterial / ObservedMaterial are the anti-lie guard fields: what the
	// user declared vs what an independent witness actually saw.
	ClaimedMaterial  string `gorm:"column:claimed_material;type:varchar(16);not null;default:''" json:"claimed_material"`
	ObservedMaterial string `gorm:"column:observed_material;type:varchar(16);not null;default:''" json:"observed_material"`
	// Reason is the stable, human-readable WHY (anti-greenwashing disclosure).
	Reason string `gorm:"column:reason;type:varchar(255);not null;default:''" json:"reason"`
	// EvidenceJSON stores the serialized []CredentialEvidenceRow.
	EvidenceJSON string    `gorm:"column:evidence_json;type:text" json:"-"`
	CreatedAt    time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
}

// TableName pins the physical table name.
func (CredentialEvent) TableName() string { return "credential_events" }

// SetEvidence serializes the evidence rows into EvidenceJSON. Empty slice ->
// "[]" so the column is always valid JSON.
func (c *CredentialEvent) SetEvidence(rows []CredentialEvidenceRow) error {
	if len(rows) == 0 {
		c.EvidenceJSON = "[]"
		return nil
	}
	data, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	c.EvidenceJSON = string(data)
	return nil
}

// Evidence deserializes EvidenceJSON. Empty column -> empty slice; malformed ->
// error. Mirrors ProductBOM.Items so the 履历 reader can always render a
// credential even when no raw witnesses were captured.
func (c *CredentialEvent) Evidence() ([]CredentialEvidenceRow, error) {
	if c.EvidenceJSON == "" {
		return []CredentialEvidenceRow{}, nil
	}
	var rows []CredentialEvidenceRow
	if err := json.Unmarshal([]byte(c.EvidenceJSON), &rows); err != nil {
		return nil, err
	}
	return rows, nil
}
