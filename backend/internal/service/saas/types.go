package saas

import (
	"fmt"
	"time"
)

// Tenant represents a SaaS customer organization.
type Tenant struct {
	ID                 uint64    `json:"id"`
	Name               string    `json:"name"`
	OrgID              uint64    `json:"org_id"`
	SubscriptionID     uint64    `json:"subscription_id"`
	PlanCode           string    `json:"plan_code"`
	Status             string    `json:"status"` // ACTIVE/SUSPENDED/CANCELLED
	Features           []string  `json:"features,omitempty"`
	Meta               map[string]interface{} `json:"meta,omitempty"`
	APIKey             string    `json:"api_key,omitempty"`
	LastLoginAt        time.Time `json:"last_login_at,omitempty"`
	CurrentPassportCount int     `json:"current_passport_count,omitempty"`
	CurrentAPIUseCount int       `json:"current_api_use_count,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// TenantStats holds aggregated statistics for a tenant.
type TenantStats struct {
	TenantID           uint64  `json:"tenant_id"`
	TotalPassports     int     `json:"total_passports"`
	TotalAPIUses       int     `json:"total_api_uses"`
	TotalCarbonKg      float64 `json:"total_carbon_kg"`
	TotalRecyclingKg   float64 `json:"total_recycling_kg"`
	TotalPoints        int     `json:"total_points"`
	ActiveUsers        int     `json:"active_users"`
	ActiveDPPs         int     `json:"active_dpps"`
	TradesThisMonth    int     `json:"trades_this_month"`
	RevenueThisMonth   float64 `json:"revenue_this_month"`
	LastActivityAt     time.Time `json:"last_activity_at"`
}

// DashboardWidget represents a widget displayed on the management dashboard.
type DashboardWidget struct {
	ID          string      `json:"id"`
	Title       string      `json:"title"`
	Type        string      `json:"type"` // CHART/TABLE/METRIC/KPI
	Data        interface{} `json:"data"`
	UpdatedAt   time.Time   `json:"updated_at"`
	RefreshRate string      `json:"refresh_rate"` // 5m/15m/1h/1d
}

// ComplianceReport is an auto-generated compliance report.
type ComplianceReport struct {
	ID              uint64    `json:"id"`
	TenantID        uint64    `json:"tenant_id"`
	ReportType      string    `json:"report_type"` // ESPR/PPWR/DPP/LOCAL
	Period          string    `json:"period"`      // YYYY-MM
	Status          string    `json:"status"`      // DRAFT/VERIFIED/PUBLISHED
	FileURL         string    `json:"file_url"`
	Summary         string    `json:"summary"`
	Issues          []string  `json:"issues,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	PublishedAt     time.Time `json:"published_at,omitempty"`
}

// APIKey represents an API key for tenant access.
type APIKey struct {
	ID         uint64    `json:"id"`
	TenantID   uint64    `json:"tenant_id"`
	Name       string    `json:"name"`
	Key        string    `json:"key,omitempty"` // Only shown at creation
	LastUsedAt time.Time `json:"last_used_at,omitempty"`
	ExpiresAt  time.Time `json:"expires_at,omitempty"`
	Status     string    `json:"status"` // ACTIVE/REVOKED/EXPIRED
	CreatedAt  time.Time `json:"created_at"`
}

// UsageQuota tracks resource usage against subscription limits.
type UsageQuota struct {
	TenantID         uint64  `json:"tenant_id"`
	PeriodStart      time.Time `json:"period_start"`
	PeriodEnd        time.Time `json:"period_end"`
	PlannedPassports int     `json:"planned_passports"`
	ActualPassports  int     `json:"actual_passports"`
	PlannedAPIUses   int     `json:"planned_api_uses"`
	ActualAPIUses    int     `json:"actual_api_uses"`
	OveragePassports int     `json:"overage_passports"`
	OverageAPIUses   int     `json:"overage_api_uses"`
	UtilizationRate  float64 `json:"utilization_rate"` // percentage
	Status           string  `json:"status"` // OK/WARNING/EXCEEDED
}

// GenerateAPIKey creates a new API key.
func GenerateAPIKey() string {
	return fmt.Sprintf("plc_%s_%d", time.Now().Format("20060102"), time.Now().UnixNano())
}

// IsKeyExpired checks if an API key has expired.
func IsKeyExpired(key APIKey) bool {
	return !key.ExpiresAt.IsZero() && time.Now().After(key.ExpiresAt)
}

// CalculateUtilizationRate computes the quota utilization percentage.
func CalculateUtilizationRate(actual, planned int) float64 {
	if planned <= 0 {
		return 0
	}
	return float64(actual) / float64(planned) * 100
}

// DetermineQuotaStatus returns the status based on utilization rate.
func DetermineQuotaStatus(rate float64) string {
	if rate >= 100 {
		return "EXCEEDED"
	}
	if rate >= 80 {
		return "WARNING"
	}
	return "OK"
}

// ReportStatus transitions the compliance report status.
func ReportStatusTransition(current, target string) (bool, error) {
	validTransitions := map[string][]string{
		"DRAFT":    {"VERIFIED", "DRAFT"},
		"VERIFIED": {"PUBLISHED", "DRAFT"},
		"PUBLISHED": {"PUBLISHED"},
	}
	valid, ok := validTransitions[current]
	if !ok {
		return false, fmt.Errorf("saas: invalid current status %s", current)
	}
	for _, v := range valid {
		if v == target {
			return true, nil
		}
	}
	return false, fmt.Errorf("saas: invalid transition from %s to %s", current, target)
}
