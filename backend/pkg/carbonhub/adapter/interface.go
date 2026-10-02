package adapter

import (
	"context"
	"time"
)

// PlatformAdapter defines the interface for integrating with a third-party
// carbon data platform (e.g., Didi, Tencent Maps, Alipay).
//
// Each platform implements this interface to normalize its unique data format
// into PlastiChain's unified CarbonRecord model.
type PlatformAdapter interface {
	// PlatformID returns the unique identifier for this platform.
	PlatformID() string

	// AuthURL returns the OAuth2 authorization URL for the platform.
	AuthURL(state string) string

	// ExchangeCode exchanges an OAuth authorization code for access tokens.
	// Returns access token, refresh token, and expiry.
	ExchangeCode(ctx context.Context, code string) (AccessToken, error)

	// FetchCarbonRecords retrieves carbon reduction records for a user
	// within the given time range. Returns normalized records.
	FetchCarbonRecords(ctx context.Context, userID uint64, from, to time.Time) ([]CarbonRecord, error)

	// VerifyRecord verifies the integrity of a single record using
	// platform-specific cryptographic proof.
	VerifyRecord(ctx context.Context, recordID string) (bool, error)
}

// AccessToken holds OAuth2.0 tokens from a platform.
type AccessToken struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresAt    time.Time `json:"expires_at"`
	TokenType    string    `json:"token_type"`
}

// CarbonRecord is the unified carbon reduction record format.
type CarbonRecord struct {
	SourceID       string    `json:"source_id"`
	ActivityType   string    `json:"activity_type"`
	ActivityDesc   string    `json:"activity_desc"`
	DistanceKm     float64   `json:"distance_km"`
	DurationMin    int       `json:"duration_min"`
	EmissionKgCO2  float64   `json:"emission_kg_co2"`
	ReductionKgCO2 float64   `json:"reduction_kg_co2"`
	Methodology    string    `json:"methodology"`
	ExternalHash   string    `json:"external_hash"`
	RecordedAt     time.Time `json:"recorded_at"`
}

// EmissionFactor defines a carbon emission factor for a specific activity.
type EmissionFactor struct {
	ActivityType string  `json:"activity_type"`
	FactorValue  float64 `json:"factor_value"`
	FactorUnit   string  `json:"factor_unit"`
	Methodology  string  `json:"methodology"`
}
