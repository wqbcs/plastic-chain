package retention

import (
	"testing"
	"time"
)

func TestNewDefaultPolicy(t *testing.T) {
	p := NewDefaultPolicy()
	if p.Years != 15 {
		t.Errorf("Years = %d, want 15", p.Years)
	}
}

func TestGetArchiveStatusActive(t *testing.T) {
	p := NewDefaultPolicy()
	// Created 1 year ago - should be active
	created := time.Now().AddDate(-1, 0, 0)
	status := p.GetArchiveStatus(created)
	if status != ArchiveActive {
		t.Errorf("status = %v, want ArchiveActive", status)
	}
}

func TestGetArchiveStatusExpiring(t *testing.T) {
	p := NewDefaultPolicy()
	// Created 14 years 11 months 15 days ago - should be expiring (within 30 days)
	created := time.Now().AddDate(-14, -11, -15)
	status := p.GetArchiveStatus(created)
	if status != ArchiveExpiring {
		t.Errorf("status = %v, want ArchiveExpiring", status)
	}
}

func TestGetArchiveStatusExpired(t *testing.T) {
	p := NewDefaultPolicy()
	// Created 16 years ago - should be expired
	created := time.Now().AddDate(-16, 0, 0)
	status := p.GetArchiveStatus(created)
	if status != ArchiveExpired {
		t.Errorf("status = %v, want ArchiveExpired", status)
	}
}

func TestDaysUntilExpiry(t *testing.T) {
	p := NewDefaultPolicy()
	// Created 14 years ago
	created := time.Now().AddDate(-14, 0, 0)
	days := p.DaysUntilExpiry(created)
	if days <= 0 || days > 365*2 {
		t.Errorf("DaysUntilExpiry = %d, want between 0 and 730", days)
	}
}

func TestExpiryNotification(t *testing.T) {
	p := NewDefaultPolicy()
	msg := p.ExpiryNotification("BATCH-001", "2024-01-01", 30)
	if msg == "" {
		t.Error("ExpiryNotification should not be empty")
	}
	if len(msg) < 10 {
		t.Errorf("ExpiryNotification too short: %q", msg)
	}
}
