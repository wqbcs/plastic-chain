package model

import "time"

// OrgCertAuditLog is the minimal audit trail for producer-certification
// marking / revoking / updating (R12 CO-3). There is no general-purpose audit
// framework in the codebase, so this purpose-built table carries only the
// before/after snapshots of the certification fields plus the actor and action
// (see docs/R12-co3-ARCHITECTURE.md §8.2).
type OrgCertAuditLog struct {
	ID         uint64 `gorm:"primaryKey;autoIncrement" json:"id"`
	OrgID      uint64 `gorm:"column:org_id;type:bigint unsigned;not null;index" json:"org_id"`
	OperatorID uint64 `gorm:"column:operator_id;type:bigint unsigned;not null;default:0" json:"operator_id"`
	// Action is one of OrgCertActionMark / OrgCertActionRevoke / OrgCertActionUpdate.
	Action     string    `gorm:"column:action;type:varchar(16);not null" json:"action"`
	BeforeJSON string    `gorm:"column:before_json;type:text" json:"before_json"` // certification field snapshot before the change (JSON)
	AfterJSON  string    `gorm:"column:after_json;type:text" json:"after_json"`   // certification field snapshot after the change (JSON)
	CreatedAt  time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
}

// TableName pins the physical table name.
func (OrgCertAuditLog) TableName() string { return "organization_cert_audit_logs" }

// Producer-certification audit actions.
const (
	OrgCertActionMark   = "MARK"   // certified: false -> true
	OrgCertActionRevoke = "REVOKE" // certified: true  -> false (history preserved)
	OrgCertActionUpdate = "UPDATE" // field change while staying certified
)

// OrgCertAuditSnapshot is the JSON shape stored in BeforeJSON / AfterJSON.
// Keeping it in the model package lets the service layer (de)serialize without
// importing the model into itself cyclically.
type OrgCertAuditSnapshot struct {
	Certified      bool   `json:"certified"`
	CertType       string `json:"cert_type"`
	CertNo         string `json:"cert_no"`
	CertIssuedAt   string `json:"cert_issued_at"`  // RFC3339 UTC+8 or ""
	CertExpiresAt  string `json:"cert_expires_at"` // RFC3339 UTC+8 or ""
	CertLogoURL    string `json:"cert_logo_url"`
	FactoryTourURL string `json:"factory_tour_url"`
}
