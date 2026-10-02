package model

import "time"

// TreeProject represents a real-world tree planting project that users can support
// through their carbon credits or planet unlocks.
//
// This implements the "virtual→real feedback loop" per Ant Forest model:
// users earn virtual rewards (planets, points) which can be converted into
// real environmental impact (tree planting, conservation).
type TreeProject struct {
	ID               uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	ProjectCode      string    `gorm:"column:project_code;type:varchar(32);not null;uniqueIndex" json:"project_code"`
	Name             string    `gorm:"column:name;type:varchar(255);not null" json:"name"`
	Description      string    `gorm:"column:description;type:text" json:"description"`
	Location         string    `gorm:"column:location;type:varchar(255);not null" json:"location"`           // e.g. "Inner Mongolia, China"
	Coordinates      string    `gorm:"column:coordinates;type:varchar(64)" json:"coordinates,omitempty"`      // "lat,lng"
	TreeSpecies      string    `gorm:"column:tree_species;type:varchar(128);not null" json:"tree_species"`    // e.g. "Haloxylon ammodendron"
	CostPerTreeYuan  float64   `gorm:"column:cost_per_tree_yuan;type:decimal(10,2);not null" json:"cost_per_tree_yuan"`
	CarbonOffsetPerTreeKg float64 `gorm:"column:carbon_offset_per_tree_kg;type:decimal(10,2);not null" json:"carbon_offset_per_tree_kg"`
	TotalTrees       int64     `gorm:"column:total_trees;type:bigint;not null;default:0" json:"total_trees"`
	PlantedTrees     int64     `gorm:"column:planted_trees;type:bigint;not null;default:0" json:"planted_trees"`
	SurvivalRatePct  float64   `gorm:"column:survival_rate_pct;type:decimal(5,2);not null;default:70" json:"survival_rate_pct"` // %
	Co2SequesteredKg float64   `gorm:"column:co2_sequestered_kg;type:decimal(12,2);not null;default:0" json:"co2_sequestered_kg"`
	ImageURL         string    `gorm:"column:image_url;type:varchar(512);default:''" json:"image_url"`
	Status           string    `gorm:"column:status;type:varchar(16);not null;default:'ACTIVE'" json:"status"`
	// VerifiedBy is the third-party verifier (e.g. "CCBAB", "Verra", "Gold Standard").
	VerifiedBy string `gorm:"column:verified_by;type:varchar(64);default:''" json:"verified_by"`
	// VerifiedAt is when the project was last verified.
	VerifiedAt *time.Time `gorm:"column:verified_at" json:"verified_at,omitempty"`
	CreatedAt  time.Time  `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt  time.Time  `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName pins the physical table name.
func (TreeProject) TableName() string { return "tree_projects" }

// TreeProjectStatus constants.
const (
	TreeProjectActive   = "ACTIVE"
	TreeProjectComplete = "COMPLETE"
	TreeProjectPaused   = "PAUSED"
)

// UserTreePlanting tracks a user's contribution to real tree planting projects.
type UserTreePlanting struct {
	ID           uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID       uint64    `gorm:"column:user_id;type:bigint unsigned;not null;index" json:"user_id"`
	ProjectID    uint64    `gorm:"column:project_id;type:bigint unsigned;not null;index" json:"project_id"`
	TreesPlanted int       `gorm:"column:trees_planted;type:int;not null;default:1" json:"trees_planted"`
	CostYuan     float64   `gorm:"column:cost_yuan;type:decimal(10,2);not null" json:"cost_yuan"`
	CarbonOffsetKg float64 `gorm:"column:carbon_offset_kg;type:decimal(10,2);not null" json:"carbon_offset_kg"`
	// CertificateURL is the URL to the user's digital certificate.
	CertificateURL string `gorm:"column:certificate_url;type:varchar(512);default:''" json:"certificate_url,omitempty"`
	// LocationPhotoURL is the satellite photo of the planting location.
	LocationPhotoURL string `gorm:"column:location_photo_url;type:varchar(512);default:''" json:"location_photo_url,omitempty"`
	PlantedAt        time.Time `gorm:"column:planted_at;not null" json:"planted_at"`
	CreatedAt        time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
}

// TableName pins the physical table name.
func (UserTreePlanting) TableName() string { return "user_tree_plantings" }

// CarbonCreditTransaction tracks carbon credit exchanges (virtual→real conversion).
type CarbonCreditTransaction struct {
	ID               uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID           uint64    `gorm:"column:user_id;type:bigint unsigned;not null;index" json:"user_id"`
	TransactionType  string    `gorm:"column:transaction_type;type:varchar(32);not null" json:"transaction_type"` // "PLANET_UNLOCK", "DIRECT_PURCHASE", "RECYCLING_BONUS"
	SourceDPPBatchNo string    `gorm:"column:source_dpp_batch_no;type:varchar(32);default:''" json:"source_dpp_batch_no,omitempty"`
	CreditsUsed      float64   `gorm:"column:credits_used_kg;type:decimal(10,4);not null" json:"credits_used_kg"`
	CreditsBefore    float64   `gorm:"column:credits_before_kg;type:decimal(10,4);not null" json:"credits_before_kg"`
	CreditsAfter     float64   `gorm:"column:credits_after_kg;type:decimal(10,4);not null" json:"credits_after_kg"`
	RewardType       string    `gorm:"column:reward_type;type:varchar(32);not null" json:"reward_type"` // "TREE_PLANTING", "CONSERVATION", "RENEWABLE_ENERGY"
	RewardID         uint64    `gorm:"column:reward_id;type:bigint unsigned;not null" json:"reward_id"`
	Amount           float64   `gorm:"column:amount;type:decimal(10,4);not null" json:"amount"` // quantity or cost
	Currency         string    `gorm:"column:currency;type:varchar(8);not null;default:'CNY'" json:"currency"`
	ReceiptURL       string    `gorm:"column:receipt_url;type:varchar(512);default:''" json:"receipt_url,omitempty"`
	CreatedAt        time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
}

// TableName pins the physical table name.
func (CarbonCreditTransaction) TableName() string { return "carbon_credit_transactions" }

// CarbonCreditTransactionType constants.
const (
	TransactionPlanetUnlock  = "PLANET_UNLOCK"
	TransactionDirectPurchase = "DIRECT_PURCHASE"
	TransactionRecyclingBonus = "RECYCLING_BONUS"
)

// RewardType constants.
const (
	RewardTypeTreePlanting    = "TREE_PLANTING"
	RewardTypeConservation    = "CONSERVATION"
	RewardTypeRenewableEnergy = "RENEWABLE_ENERGY"
)

// UserImpactStats aggregates a user's environmental impact across all activities.
type UserImpactStats struct {
	UserID                uint64  `json:"user_id"`
	TotalCarbonReductionKg float64 `json:"total_carbon_reduction_kg"` // From recycling and low-carbon activities
	TotalTreesPlanted     int64   `json:"total_trees_planted"`
	TotalCreditsRedeemedKg float64 `json:"total_credits_redeemed_kg"`
	TotalConservationAreaSqm float64 `json:"total_conservation_area_sqm"`
	PlanetsUnlocked       int     `json:"planets_unlocked"`
	TransactionsCount     int64   `json:"transactions_count"`
}
