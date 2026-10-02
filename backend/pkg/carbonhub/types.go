package carbonhub

import "time"

// PlatformID uniquely identifies a carbon data platform.
type PlatformID string

const (
	PlatformDidi       PlatformID = "didi"
	PlatformTencentMap PlatformID = "tencent_map"
	PlatformAlipay     PlatformID = "alipay"
	PlatformWeChat     PlatformID = "wechat"
	PlatformElectric   PlatformID = "electric"
)

// AuthorizationStatus tracks the OAuth2.0 authorization state.
type AuthorizationStatus int

const (
	AuthUnauthorized AuthorizationStatus = iota
	AuthPending
	AuthAuthorized
	AuthRevoked
)

// PlatformAccount represents a user's authorized connection to a third-party
// carbon data platform.
type PlatformAccount struct {
	ID            uint64         `json:"id"`
	UserID        uint64         `json:"user_id"`
	Platform      PlatformID     `json:"platform"`
	OpenID        string         `json:"open_id"`           // Platform-specific user identifier
	AccessToken   string         `json:"-"`                 // Encrypted, never serialized
	RefreshToken  string         `json:"-"`                 // Encrypted, never serialized
	TokenExpiry   time.Time      `json:"token_expiry"`
	AuthStatus    AuthorizationStatus `json:"auth_status"`
	Metadata      string         `json:"metadata"` // JSON-encoded extra data
	CreatedAt     time.Time      `json:"created_at"`
	AuthorizedAt  time.Time      `json:"authorized_at"`
}

// TableName pins the physical table name.
func (PlatformAccount) TableName() string { return "platform_accounts" }

// CarbonRecord is a normalized carbon reduction record from any platform.
type CarbonRecord struct {
	ID            uint64      `json:"id"`
	UserID        uint64      `json:"user_id"`
	Platform      PlatformID  `json:"platform"`
	SourceID      string      `json:"source_id"` // Original platform record ID
	ActivityType  string      `json:"activity_type"`
	ActivityDesc  string      `json:"activity_desc"`
	ReductionKgCO2 float64    `json:"reduction_kg_co2"`
	EmissionFactor string   `json:"emission_factor"` // e.g. "0.5835 kgCO2/km"
	Methodology    string     `json:"methodology"`     // e.g. "DB11/T 3043"
	StartTime      time.Time  `json:"start_time"`
	EndTime        time.Time  `json:"end_time"`
	Verified       bool       `json:"verified"`
	ExternalHash   string     `json:"external_hash"` // Integrity hash from source
	CreatedAt      time.Time  `json:"created_at"`
}

// TableName pins the physical table name.
func (CarbonRecord) TableName() string { return "carbon_records" }

// CarbonBalance tracks the cumulative carbon reduction for a user.
type CarbonBalance struct {
	ID                uint64  `json:"id"`
	UserID            uint64  `json:"user_id"`
	TotalReductionKg  float64 `json:"total_reduction_kg"`
	VerifiedReductionKg float64 `json:"verified_reduction_kg"`
	CurrentPoints     int64   `json:"current_points"`
	LastSyncAt        time.Time `json:"last_sync_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// TableName pins the physical table name.
func (CarbonBalance) TableName() string { return "carbon_balances" }

// SyncJob tracks an active or completed data sync from a platform.
type SyncJob struct {
	ID          uint64      `json:"id"`
	UserID      uint64      `json:"user_id"`
	Platform    PlatformID  `json:"platform"`
	Status      string      `json:"status"` // PENDING, RUNNING, DONE, FAILED
	RecordsFetched int      `json:"records_fetched"`
	RecordsInserted int     `json:"records_inserted"`
	ErrorMsg    string      `json:"error_msg"`
	CreatedAt   time.Time   `json:"created_at"`
	FinishedAt  *time.Time  `json:"finished_at"`
}

// TableName pins the physical table name.
func (SyncJob) TableName() string { return "sync_jobs" }

// EmissionFactor defines a carbon emission/reduction factor for a specific
// activity type and methodology.
type EmissionFactor struct {
	ID            uint64  `json:"id"`
	ActivityType  string  `json:"activity_type"`
	Methodology   string  `json:"methodology"`   // e.g. "DB11/T 3043", "shenzhen"
	FactorValue   float64 `json:"factor_value"`  // kgCO2e per unit
	FactorUnit    string  `json:"factor_unit"`   // e.g. "kgCO2e/km", "kgCO2e/kWh"
	SourceName    string  `json:"source_name"`
	SourceURL     string  `json:"source_url"`
	EffectiveFrom time.Time `json:"effective_from"`
	EffectiveTo   *time.Time `json:"effective_to"`
	IsActive      bool    `json:"is_active"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// TableName pins the physical table name.
func (EmissionFactor) TableName() string { return "emission_factors" }
