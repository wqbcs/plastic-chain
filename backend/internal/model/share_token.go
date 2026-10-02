package model

import (
	"time"

	"gorm.io/gorm"
)

// ShareToken represents a time-limited, single-use token that an integrator
// can generate to share a user's carbon data with a third party (e.g. a consumer
// scanning a QR code) without exposing the integrator's API key.
//
// Design:
//   - Token is a random 32-byte hex string (96-bit security).
//   - TTL defaults to 24h from creation; configurable at generation time.
//   - Single-use: consumed after first successful verification.
//   - Scopes: "carbon:user:<user_id>" — limits access to a specific user's data.
type ShareToken struct {
	gorm.Model
	// Token is the opaque share token (hex-encoded).
	Token string `gorm:"type:varchar(64);uniqueIndex;not null"`
	// UserID is the owner of the carbon data being shared.
	UserID uint64 `gorm:"index;not null"`
	// Scope defines what the token grants access to (e.g. "carbon:user:123").
	Scope string `gorm:"type:varchar(128);not null"`
	// TTLSeconds is the token's lifetime in seconds.
	TTLSeconds int `gorm:"default:86400"`
	// ConsumedAt is set when the token is first used; nil = unused.
	ConsumedAt *time.Time
}

// IsActive checks whether the token has not expired and has not been consumed.
func (s *ShareToken) IsActive() bool {
	if s.ConsumedAt != nil {
		return false
	}
	return time.Now().Before(s.CreatedAt.Add(time.Duration(s.TTLSeconds) * time.Second))
}
