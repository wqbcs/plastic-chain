package retention

import (
	"fmt"
	"time"
)

// ArchiveStatus represents the retention status of a DPP record.
type ArchiveStatus int

const (
	// ArchiveActive means the record is within its retention period.
	ArchiveActive ArchiveStatus = iota
	// ArchiveExpiring means the record is about to expire (within 30 days).
	ArchiveExpiring
	// ArchiveExpired means the record has exceeded its retention period.
	ArchiveExpired
)

// Policy defines retention rules for DPP records.
type Policy struct {
	Years int
}

// NewDefaultPolicy returns a policy with 15-year retention per ESPR Art. 5(4).
func NewDefaultPolicy() *Policy {
	return &Policy{Years: 15}
}

// GetArchiveStatus returns the current retention status based on creation date.
func (p *Policy) GetArchiveStatus(created time.Time) ArchiveStatus {
	expiry := created.AddDate(p.Years, 0, 0)
	now := time.Now()
	if now.After(expiry) {
		return ArchiveExpired
	}
	daysUntil := int(expiry.Sub(now).Hours() / 24)
	if daysUntil <= 30 {
		return ArchiveExpiring
	}
	return ArchiveActive
}

// DaysUntilExpiry returns the number of days until the retention period expires.
func (p *Policy) DaysUntilExpiry(created time.Time) int {
	expiry := created.AddDate(p.Years, 0, 0)
	return int(expiry.Sub(time.Now()).Hours() / 24)
}

// ExpiryNotification returns a human-readable notification message.
func (p *Policy) ExpiryNotification(batchNo, date string, days int) string {
	return fmt.Sprintf("DPP record for batch %s (created %s) will expire in %d days", batchNo, date, days)
}
