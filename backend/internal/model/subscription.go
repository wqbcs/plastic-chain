package model

import (
	"strconv"
	"time"
)

// BaseModel is the common embedded struct for all models.
type BaseModel struct {
	ID        uint64    `gorm:"primary_key;autoIncrement" json:"id"`
	CreatedAt time.Time `gorm:"autoCreateTime;not null" json:"created_at"`
	UpdatedAt time.Time `gorm:"autoUpdateTime;not null" json:"updated_at"`
}

// Tier defines the three-tier partner model:
// Referral (Tier1), Solution (Tier2), Strategic (Tier3).
type PartnerTier int

const (
	PartnerTierReferral PartnerTier = iota + 1
	PartnerTierSolution
	PartnerTierStrategic
)

// PartnerTierLabel maps tier to human-readable name.
func (t PartnerTier) Label() string {
	switch t {
	case PartnerTierReferral:
		return "referral"
	case PartnerTierSolution:
		return "solution"
	case PartnerTierStrategic:
		return "strategic"
	default:
		return "unknown"
	}
}

// CommissionRate returns the commission percentage for this tier.
func (t PartnerTier) CommissionRate() float64 {
	switch t {
	case PartnerTierReferral:
		return 0.20
	case PartnerTierSolution:
		return 0.25
	case PartnerTierStrategic:
		return 0.30
	default:
		return 0
	}
}

// BillingCycle defines the billing period.
type BillingCycle int

const (
	BillingCycleMonthly BillingCycle = iota + 1
	BillingCycleQuarterly
	BillingCycleAnnually
)

func (b BillingCycle) Label() string {
	switch b {
	case BillingCycleMonthly:
		return "monthly"
	case BillingCycleQuarterly:
		return "quarterly"
	case BillingCycleAnnually:
		return "annually"
	default:
		return "unknown"
	}
}

// PlanStatus defines the lifecycle of a subscription plan.
type PlanStatus int

const (
	PlanStatusDraft PlanStatus = iota + 1
	PlanStatusActive
	PlanStatusArchived
)

func (p PlanStatus) Label() string {
	switch p {
	case PlanStatusDraft:
		return "draft"
	case PlanStatusActive:
		return "active"
	case PlanStatusArchived:
		return "archived"
	default:
		return "unknown"
	}
}

// SubscriptionStatus defines the lifecycle of a customer subscription.
type SubscriptionStatus int

const (
	SubStatusTrial SubscriptionStatus = iota + 1
	SubStatusActive
	SubStatusPastDue
	SubStatusCancelled
	SubStatusExpired
)

func (s SubscriptionStatus) Label() string {
	switch s {
	case SubStatusTrial:
		return "trial"
	case SubStatusActive:
		return "active"
	case SubStatusPastDue:
		return "past_due"
	case SubStatusCancelled:
		return "cancelled"
	case SubStatusExpired:
		return "expired"
	default:
		return "unknown"
	}
}

// MeteringMetric defines the billing metric.
type MeteringMetric int

const (
	MetricInvalid MeteringMetric = iota
	MetricPassport MeteringMetric = iota + 1
	MetricAPICall
	MetricLCA
	MetricAIDocument
	MetricStorageGB
)

// MeteringMetricFromString converts a string to MeteringMetric.
func MeteringMetricFromString(s string) MeteringMetric {
	switch s {
	case "passport":
		return MetricPassport
	case "api_call":
		return MetricAPICall
	case "lca":
		return MetricLCA
	case "ai_document":
		return MetricAIDocument
	case "storage_gb":
		return MetricStorageGB
	default:
		return MetricInvalid
	}
}

func (m MeteringMetric) Code() string {
	switch m {
	case MetricPassport:
		return "passport"
	case MetricAPICall:
		return "api_call"
	case MetricLCA:
		return "lca"
	case MetricAIDocument:
		return "ai_document"
	case MetricStorageGB:
		return "storage_gb"
	default:
		return "unknown"
	}
}

// Plan represents a subscription plan (e.g., Starter/Growth/Enterprise).
type Plan struct {
	BaseModel
	Name            string  `gorm:"type:varchar(64);not null;uniqueIndex" json:"name"`
	Code            string  `gorm:"type:varchar(32);not null;uniqueIndex" json:"code"`
	Description     string  `gorm:"type:text" json:"description"`
	Status          PlanStatus `gorm:"type:smallint;not null;default:1" json:"status"`
	BasePrice       float64 `gorm:"type:decimal(10,2);not null;default:0" json:"base_price"`       // monthly base price
	Currency        string  `gorm:"type:varchar(3);not null;default:'CNY'" json:"currency"`
	BillingCycle    BillingCycle `gorm:"type:smallint;not null;default:1" json:"billing_cycle"`
	IncludedPassports int     `gorm:"type:int;not null;default:0" json:"included_passports"`
	IncludedAPICalls int      `gorm:"type:int;not null;default:0" json:"included_api_calls"`
	OveragePricePerPassport float64 `gorm:"type:decimal(10,4);not null;default:0" json:"overage_price_per_passport"`
	OveragePricePerAPICall float64 `gorm:"type:decimal(10,6);not null;default:0" json:"overage_price_per_api_call"`
	CreatedAt       time.Time `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt       time.Time `gorm:"autoUpdateTime" json:"updated_at"`
}

func (Plan) TableName() string { return "subscription_plans" }

// Subscription represents a customer's active subscription.
type Subscription struct {
	BaseModel
	CustomerID     uint64          `gorm:"type:bigint;not null;index" json:"customer_id"`
	PlanID         uint64          `gorm:"type:bigint;not null;index" json:"plan_id"`
	Status         SubscriptionStatus `gorm:"type:smallint;not null;default:1" json:"status"`
	CurrentPassportCount int         `gorm:"type:int;not null;default:0" json:"current_passport_count"`
	CurrentAPICallCount  int         `gorm:"type:int;not null;default:0" json:"current_api_call_count"`
	BillingPeriodStart time.Time    `gorm:"type:datetime;not null" json:"billing_period_start"`
	BillingPeriodEnd   time.Time    `gorm:"type:datetime;not null" json:"billing_period_end"`
	LastMeteredAt      time.Time    `gorm:"type:datetime" json:"last_metered_at"`
	TotalCharges       float64      `gorm:"type:decimal(12,2);not null;default:0" json:"total_charges"`
	OverageCharges     float64      `gorm:"type:decimal(12,2);not null;default:0" json:"overage_charges"`
	CreatedAt          time.Time    `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt          time.Time    `gorm:"autoUpdateTime" json:"updated_at"`
}

func (Subscription) TableName() string { return "subscriptions" }

// MeteringEvent records a single billable event.
// Uses idempotency key to prevent double-billing.
type MeteringEvent struct {
	BaseModel
	CustomerID    uint64          `gorm:"type:bigint;not null;index" json:"customer_id"`
	Metric        MeteringMetric  `gorm:"type:smallint;not null" json:"metric"`
	Quantity      float64         `gorm:"type:decimal(12,4);not null;default:1" json:"quantity"`
	IDempotencyKey string         `gorm:"type:varchar(128);not null;uniqueIndex" json:"idempotency_key"`
	Source         string          `gorm:"type:varchar(64)" json:"source"` // e.g., "dpp_create", "api_call"
	RecordedAt     time.Time       `gorm:"type:datetime;not null" json:"recorded_at"`
	CreatedAt      time.Time       `gorm:"autoCreateTime" json:"created_at"`
}

func (MeteringEvent) TableName() string { return "metering_events" }

// Partnership represents a partner organization.
type Partnership struct {
	BaseModel
	Name        string          `gorm:"type:varchar(128);not null" json:"name"`
	OrgID       uint64          `gorm:"type:bigint;not null;index" json:"org_id"`
	Tier        PartnerTier     `gorm:"type:smallint;not null;default:1" json:"tier"`
	Status      string          `gorm:"type:varchar(20);not null;default:'active'" json:"status"`
	ContactName string          `gorm:"type:varchar(64)" json:"contact_name"`
	ContactEmail string         `gorm:"type:varchar(128)" json:"contact_email"`
	TotalReferrals int            `gorm:"type:int;not null;default:0" json:"total_referrals"`
	TotalEarned  float64         `gorm:"type:decimal(12,2);not null;default:0" json:"total_earned"`
	CreatedAt    time.Time       `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt    time.Time       `gorm:"autoUpdateTime" json:"updated_at"`
}

func (Partnership) TableName() string { return "partnerships" }

// Commission records a partner's earned commission.
type Commission struct {
	BaseModel
	PartnershipID uint64        `gorm:"type:bigint;not null;index" json:"partnership_id"`
	CustomerID    uint64        `gorm:"type:bigint;not null;index" json:"customer_id"`
	SubscriptionID uint64       `gorm:"type:bigint;not null" json:"subscription_id"`
	Amount        float64       `gorm:"type:decimal(12,2);not null" json:"amount"`
	Tier          PartnerTier   `gorm:"type:smallint;not null" json:"tier"`
	Status        string        `gorm:"type:varchar(20);not null;default:'pending'" json:"status"`
	InvoiceID     string        `gorm:"type:varchar(64)" json:"invoice_id"`
	PaidAt        time.Time     `gorm:"type:datetime" json:"paid_at"`
	CreatedAt     time.Time     `gorm:"autoCreateTime" json:"created_at"`
}

func (Commission) TableName() string { return "commissions" }

// BillingSnapshot captures the metering state at the end of a billing period.
type BillingSnapshot struct {
	BaseModel
	CustomerID       uint64      `gorm:"type:bigint;not null;index" json:"customer_id"`
	SubscriptionID   uint64      `gorm:"type:bigint;not null;index" json:"subscription_id"`
	PeriodStart      time.Time   `gorm:"type:datetime;not null" json:"period_start"`
	PeriodEnd        time.Time   `gorm:"type:datetime;not null" json:"period_end"`
	TotalPassports   int         `gorm:"type:int;not null;default:0" json:"total_passports"`
	TotalAPICalls    int         `gorm:"type:int;not null;default:0" json:"total_api_calls"`
	OveragePassports int         `gorm:"type:int;not null;default:0" json:"overage_passports"`
	OverageAPICalls  int         `gorm:"type:int;not null;default:0" json:"overage_api_calls"`
	BaseCharge       float64     `gorm:"type:decimal(12,2);not null;default:0" json:"base_charge"`
	OverageCharge    float64     `gorm:"type:decimal(12,2);not null;default:0" json:"overage_charge"`
	TotalCharge      float64     `gorm:"type:decimal(12,2);not null;default:0" json:"total_charge"`
	InvoiceID        string      `gorm:"type:varchar(64)" json:"invoice_id"`
	CreatedAt        time.Time   `gorm:"autoCreateTime" json:"created_at"`
}

func (BillingSnapshot) TableName() string { return "billing_snapshots" }

// GenerateIdempotencyKey creates a unique idempotency key for metering events.
func GenerateIdempotencyKey(subscriptionID uint64, metric MeteringMetric, quantity float64) string {
	return "sub-" + strconv.FormatUint(subscriptionID, 10) + "-" + metric.Code() + "-" + strconv.FormatFloat(quantity, 'f', -1, 64)
}
