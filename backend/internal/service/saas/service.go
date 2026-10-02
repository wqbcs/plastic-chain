package saas

import (
	"fmt"
	"sort"
	"sync"
	"time"
)

// SaaSService manages tenant lifecycle, dashboard, and API access.
type SaaSService interface {
	// Tenant management
	CreateTenant(req CreateTenantRequest) (*Tenant, error)
	ListTenants(filters TenantFilters) ([]Tenant, error)
	GetTenant(tenantID uint64) (*Tenant, error)
	UpdateTenant(tenantID uint64, req UpdateTenantRequest) (*Tenant, error)
	SuspendTenant(tenantID uint64) error
	ReactivateTenant(tenantID uint64) error

	// Dashboard
	GetDashboard(tenantID uint64) (*DashboardData, error)
	ListWidgets(tenantID uint64) ([]DashboardWidget, error)
	GetWidget(tenantID uint64, widgetID string) (*DashboardWidget, error)

	// API keys
	CreateAPIKey(tenantID uint64, req CreateAPIKeyRequest) (*APIKey, error)
	ListAPIKeys(tenantID uint64) ([]APIKey, error)
	RevokeAPIKey(tenantID, keyID uint64) error
	ValidateAPIKey(key string) (*Tenant, error)

	// Usage tracking
	GetUsageQuota(tenantID uint64) (*UsageQuota, error)
	RecordAPICall(tenantID uint64) error
	RecordPassport(tenantID uint64) error

	// Compliance reports
	GenerateComplianceReport(req GenerateReportRequest) (*ComplianceReport, error)
	ListComplianceReports(tenantID uint64) ([]ComplianceReport, error)
	PublishReport(tenantID, reportID uint64) error

	// Analytics
	GetTenantAnalytics(tenantID uint64, period string) (*TenantAnalytics, error)
}

// CreateTenantRequest represents the input for creating a tenant.
type CreateTenantRequest struct {
	Name           string            `json:"name"`
	OrgID          uint64            `json:"org_id"`
	PlanCode       string            `json:"plan_code"`
	Features       []string          `json:"features,omitempty"`
	Meta           map[string]interface{} `json:"meta,omitempty"`
}

// UpdateTenantRequest represents the input for updating a tenant.
type UpdateTenantRequest struct {
	Name     string            `json:"name,omitempty"`
	Features []string          `json:"features,omitempty"`
	Meta     map[string]interface{} `json:"meta,omitempty"`
}

// TenantFilters represents query parameters for listing tenants.
type TenantFilters struct {
	PlanCode string `json:"plan_code"`
	Status   string `json:"status"`
	Limit    int    `json:"limit"`
	Offset   int    `json:"offset"`
}

// CreateAPIKeyRequest represents the input for creating an API key.
type CreateAPIKeyRequest struct {
	Name      string    `json:"name"`
	ExpiresAt time.Time `json:"expires_at,omitempty"`
}

// GenerateReportRequest represents the input for generating a compliance report.
type GenerateReportRequest struct {
	TenantID   uint64    `json:"tenant_id"`
	ReportType string    `json:"report_type"`
	Period     string    `json:"period"`
}

// DashboardData represents the complete dashboard data for a tenant.
type DashboardData struct {
	TenantID     uint64              `json:"tenant_id"`
	Stats        *TenantStats        `json:"stats"`
	Widgets      []DashboardWidget   `json:"widgets"`
	UsageQuota   *UsageQuota         `json:"usage_quota"`
	RecentActivity []ActivityRecord  `json:"recent_activity"`
	UpdatedAt    time.Time           `json:"updated_at"`
}

// ActivityRecord represents a recent activity.
type ActivityRecord struct {
	ID        uint64    `json:"id"`
	Type      string    `json:"type"` // PASSPORT_CREATED/API_CALL/TRADE/REPORT_GENERATED
	Timestamp time.Time `json:"timestamp"`
	Description string  `json:"description"`
	Metadata  map[string]interface{} `json:"metadata,omitempty"`
}

// TenantAnalytics represents analytics data for a tenant.
type TenantAnalytics struct {
	TenantID        uint64              `json:"tenant_id"`
	Period          string              `json:"period"`
	PassportTrend   []DailyMetric       `json:"passport_trend"`
	APITrend        []DailyMetric       `json:"api_trend"`
	RevenueTrend    []DailyMetric       `json:"revenue_trend"`
	CarbonTrend     []DailyMetric       `json:"carbon_trend"`
	TotalPassports  int                 `json:"total_passports"`
	TotalAPIUses    int                 `json:"total_api_uses"`
	TotalRevenue    float64             `json:"total_revenue"`
	TotalCarbonKg   float64             `json:"total_carbon_kg"`
}

// DailyMetric represents a daily metric data point.
type DailyMetric struct {
	Date     string  `json:"date"`
	Value    float64 `json:"value"`
	Count    int     `json:"count"`
}

// SaaSService implementation.
type saasService struct {
	mu          sync.RWMutex
	tenants     map[uint64]*Tenant
	apiKeys     map[uint64]*APIKey
	keyByValue  map[string]*APIKey
	activities  []ActivityRecord
	reports     map[uint64][]*ComplianceReport
	nextID      uint64
	nextKeyID   uint64
	analytics   map[uint64]*TenantAnalytics
}

// NewSaaSService creates a new SaaS service.
func NewSaaSService() SaaSService {
	return &saasService{
		tenants:    make(map[uint64]*Tenant),
		apiKeys:    make(map[uint64]*APIKey),
		keyByValue: make(map[string]*APIKey),
		reports:    make(map[uint64][]*ComplianceReport),
		analytics:  make(map[uint64]*TenantAnalytics),
	}
}

// CreateTenant creates a new tenant.
func (s *saasService) CreateTenant(req CreateTenantRequest) (*Tenant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if req.Name == "" {
		return nil, fmt.Errorf("saas: tenant name is required")
	}
	if req.PlanCode == "" {
		req.PlanCode = "starter"
	}

	s.nextID++
	tenant := &Tenant{
		ID:           s.nextID,
		Name:         req.Name,
		OrgID:        req.OrgID,
		PlanCode:     req.PlanCode,
		Status:       "ACTIVE",
		Features:     req.Features,
		Meta:         req.Meta,
		APIKey:       GenerateAPIKey(),
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}
	s.tenants[tenant.ID] = tenant

	s.activities = append(s.activities, ActivityRecord{
		ID:          uint64(len(s.activities)) + 1,
		Type:        "TENANT_CREATED",
		Timestamp:   time.Now(),
		Description: fmt.Sprintf("Tenant %s created", tenant.Name),
		Metadata:    map[string]interface{}{"tenant_id": tenant.ID, "plan": tenant.PlanCode},
	})

	return tenant, nil
}

// ListTenants returns tenants matching filters.
func (s *saasService) ListTenants(filters TenantFilters) ([]Tenant, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]Tenant, 0)
	for _, tenant := range s.tenants {
		if filters.PlanCode != "" && tenant.PlanCode != filters.PlanCode {
			continue
		}
		if filters.Status != "" && tenant.Status != filters.Status {
			continue
		}
		result = append(result, *tenant)
	}

	// Sort by creation time descending
	sort.Slice(result, func(i, j int) bool {
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})

	// Apply pagination
	if filters.Limit > 0 {
		start := filters.Offset
		if start > len(result) {
			start = len(result)
		}
		end := start + filters.Limit
		if end > len(result) {
			end = len(result)
		}
		result = result[start:end]
	}

	return result, nil
}

// GetTenant returns a single tenant.
func (s *saasService) GetTenant(tenantID uint64) (*Tenant, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	tenant, ok := s.tenants[tenantID]
	if !ok {
		return nil, fmt.Errorf("saas: tenant %d not found", tenantID)
	}
	return tenant, nil
}

// UpdateTenant updates a tenant.
func (s *saasService) UpdateTenant(tenantID uint64, req UpdateTenantRequest) (*Tenant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	tenant, ok := s.tenants[tenantID]
	if !ok {
		return nil, fmt.Errorf("saas: tenant %d not found", tenantID)
	}

	if req.Name != "" {
		tenant.Name = req.Name
	}
	if len(req.Features) > 0 {
		tenant.Features = req.Features
	}
	if req.Meta != nil {
		tenant.Meta = req.Meta
	}
	tenant.UpdatedAt = time.Now()

	return tenant, nil
}

// SuspendTenant suspends a tenant.
func (s *saasService) SuspendTenant(tenantID uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tenant, ok := s.tenants[tenantID]
	if !ok {
		return fmt.Errorf("saas: tenant %d not found", tenantID)
	}
	tenant.Status = "SUSPENDED"
	tenant.UpdatedAt = time.Now()
	return nil
}

// ReactivateTenant reactivates a suspended tenant.
func (s *saasService) ReactivateTenant(tenantID uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tenant, ok := s.tenants[tenantID]
	if !ok {
		return fmt.Errorf("saas: tenant %d not found", tenantID)
	}
	tenant.Status = "ACTIVE"
	tenant.UpdatedAt = time.Now()
	return nil
}

// GetDashboard returns the complete dashboard data for a tenant.
func (s *saasService) GetDashboard(tenantID uint64) (*DashboardData, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	tenant, ok := s.tenants[tenantID]
	if !ok {
		return nil, fmt.Errorf("saas: tenant %d not found", tenantID)
	}

	// Build stats
	stats := &TenantStats{
		TenantID:    tenantID,
		LastActivityAt: tenant.LastLoginAt,
	}

	// Build widgets based on tenant data
	widgets := []DashboardWidget{
		{
			ID:      "passports",
			Title:   "DPP Passports",
			Type:    "KPI",
			Data:    map[string]interface{}{"count": stats.TotalPassports, "change": "+12%"},
			UpdatedAt: time.Now(),
			RefreshRate: "5m",
		},
		{
			ID:      "carbon",
			Title:   "Carbon Footprint",
			Type:    "CHART",
			Data:    map[string]interface{}{"total_kg": stats.TotalCarbonKg, "trend": "down"},
			UpdatedAt: time.Now(),
			RefreshRate: "15m",
		},
		{
			ID:      "recycling",
			Title:   "Recycling Volume",
			Type:    "CHART",
			Data:    map[string]interface{}{"total_kg": stats.TotalRecyclingKg, "trend": "up"},
			UpdatedAt: time.Now(),
			RefreshRate: "15m",
		},
	}

	// Build recent activity
	recentActivity := make([]ActivityRecord, 0)
	for i := len(s.activities) - 1; i >= 0 && len(recentActivity) < 10; i-- {
		if s.activities[i].Metadata != nil {
			if tid, ok := s.activities[i].Metadata["tenant_id"].(uint64); ok && tid == tenantID {
				recentActivity = append(recentActivity, s.activities[i])
			}
		}
	}

	return &DashboardData{
		TenantID:       tenantID,
		Stats:          stats,
		Widgets:        widgets,
		UsageQuota:     s.getUsageQuotaInternal(tenantID),
		RecentActivity: recentActivity,
		UpdatedAt:      time.Now(),
	}, nil
}

// ListWidgets returns dashboard widgets for a tenant.
func (s *saasService) ListWidgets(tenantID uint64) ([]DashboardWidget, error) {
	dash, err := s.GetDashboard(tenantID)
	if err != nil {
		return nil, err
	}
	return dash.Widgets, nil
}

// GetWidget returns a specific widget.
func (s *saasService) GetWidget(tenantID uint64, widgetID string) (*DashboardWidget, error) {
	widgets, err := s.ListWidgets(tenantID)
	if err != nil {
		return nil, err
	}
	for _, w := range widgets {
		if w.ID == widgetID {
			return &w, nil
		}
	}
	return nil, fmt.Errorf("saas: widget %s not found", widgetID)
}

// CreateAPIKey creates a new API key for a tenant.
func (s *saasService) CreateAPIKey(tenantID uint64, req CreateAPIKeyRequest) (*APIKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.tenants[tenantID]; !ok {
		return nil, fmt.Errorf("saas: tenant %d not found", tenantID)
	}

	s.nextKeyID++
	key := &APIKey{
		ID:         s.nextKeyID,
		TenantID:   tenantID,
		Name:       req.Name,
		Key:        GenerateAPIKey(),
		ExpiresAt:  req.ExpiresAt,
		Status:     "ACTIVE",
		CreatedAt:  time.Now(),
	}
	s.apiKeys[key.ID] = key
	s.keyByValue[key.Key] = key

	return key, nil
}

// ListAPIKeys returns API keys for a tenant.
func (s *saasService) ListAPIKeys(tenantID uint64) ([]APIKey, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]APIKey, 0)
	for _, key := range s.apiKeys {
		if key.TenantID == tenantID {
			// Don't expose full key value
			k := *key
			k.Key = "***" + k.Key[len(k.Key)-8:]
			result = append(result, k)
		}
	}
	return result, nil
}

// RevokeAPIKey revokes an API key.
func (s *saasService) RevokeAPIKey(tenantID, keyID uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	key, ok := s.apiKeys[keyID]
	if !ok {
		return fmt.Errorf("saas: API key %d not found", keyID)
	}
	if key.TenantID != tenantID {
		return fmt.Errorf("saas: unauthorized to revoke key %d", keyID)
	}
	key.Status = "REVOKED"
	delete(s.keyByValue, key.Key)
	return nil
}

// ValidateAPIKey validates an API key and returns the associated tenant.
func (s *saasService) ValidateAPIKey(key string) (*Tenant, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	apiKey, ok := s.keyByValue[key]
	if !ok || apiKey.Status != "ACTIVE" {
		return nil, fmt.Errorf("saas: invalid or revoked API key")
	}
	if IsKeyExpired(*apiKey) {
		apiKey.Status = "EXPIRED"
		return nil, fmt.Errorf("saas: API key has expired")
	}

	tenant, ok := s.tenants[apiKey.TenantID]
	if !ok {
		return nil, fmt.Errorf("saas: tenant not found")
	}
	apiKey.LastUsedAt = time.Now()
	tenant.LastLoginAt = time.Now()
	return tenant, nil
}

// GetUsageQuota returns the usage quota for a tenant.
func (s *saasService) GetUsageQuota(tenantID uint64) (*UsageQuota, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.getUsageQuotaInternal(tenantID), nil
}

func (s *saasService) getUsageQuotaInternal(tenantID uint64) *UsageQuota {
	tenant, ok := s.tenants[tenantID]
	if !ok {
		return nil
	}

	quota := &UsageQuota{
		TenantID:       tenantID,
		PeriodStart:    time.Now().AddDate(0, 0, -30),
		PeriodEnd:      time.Now(),
		PlannedPassports: 100,
		PlannedAPIUses:   10000,
		ActualPassports:  tenant.CurrentPassportCount,
		ActualAPIUses:    tenant.CurrentAPIUseCount,
	}
	quota.UtilizationRate = CalculateUtilizationRate(quota.ActualPassports, quota.PlannedPassports)
	quota.Status = DetermineQuotaStatus(quota.UtilizationRate)
	return quota
}

// RecordAPICall records an API call for a tenant.
func (s *saasService) RecordAPICall(tenantID uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tenant, ok := s.tenants[tenantID]
	if !ok {
		return fmt.Errorf("saas: tenant %d not found", tenantID)
	}
	tenant.CurrentAPIUseCount++
	tenant.UpdatedAt = time.Now()
	return nil
}

// RecordPassport records a passport creation for a tenant.
func (s *saasService) RecordPassport(tenantID uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tenant, ok := s.tenants[tenantID]
	if !ok {
		return fmt.Errorf("saas: tenant %d not found", tenantID)
	}
	tenant.CurrentPassportCount++
	tenant.UpdatedAt = time.Now()
	return nil
}

// GenerateComplianceReport generates a compliance report.
func (s *saasService) GenerateComplianceReport(req GenerateReportRequest) (*ComplianceReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.tenants[req.TenantID]; !ok {
		return nil, fmt.Errorf("saas: tenant %d not found", req.TenantID)
	}

	report := &ComplianceReport{
		ID:         uint64(len(s.reports[req.TenantID])) + 1,
		TenantID:   req.TenantID,
		ReportType: req.ReportType,
		Period:     req.Period,
		Status:     "DRAFT",
		Summary:    fmt.Sprintf("Compliance report for %s period %s", req.ReportType, req.Period),
		CreatedAt:  time.Now(),
	}
	s.reports[req.TenantID] = append(s.reports[req.TenantID], report)

	s.activities = append(s.activities, ActivityRecord{
		ID:          uint64(len(s.activities)) + 1,
		Type:        "REPORT_GENERATED",
		Timestamp:   time.Now(),
		Description: fmt.Sprintf("Generated %s report for period %s", req.ReportType, req.Period),
		Metadata:    map[string]interface{}{"tenant_id": req.TenantID, "report_id": report.ID},
	})

	return report, nil
}

// ListComplianceReports returns reports for a tenant.
func (s *saasService) ListComplianceReports(tenantID uint64) ([]ComplianceReport, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	reports := s.reports[tenantID]
	result := make([]ComplianceReport, len(reports))
	for i, r := range reports {
		result[i] = *r
	}
	return result, nil
}

// PublishReport publishes a compliance report.
func (s *saasService) PublishReport(tenantID, reportID uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	reports := s.reports[tenantID]
	for i, r := range reports {
		if r.ID == reportID {
			ok, err := ReportStatusTransition(r.Status, "PUBLISHED")
			if err != nil {
				return err
			}
			if ok {
				r.Status = "PUBLISHED"
				r.PublishedAt = time.Now()
				reports[i] = r
			}
			return nil
		}
	}
	return fmt.Errorf("saas: report %d not found", reportID)
}

// GetTenantAnalytics returns analytics data for a tenant.
func (s *saasService) GetTenantAnalytics(tenantID uint64, period string) (*TenantAnalytics, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if _, ok := s.tenants[tenantID]; !ok {
		return nil, fmt.Errorf("saas: tenant %d not found", tenantID)
	}

	analytics, ok := s.analytics[tenantID]
	if !ok {
		analytics = &TenantAnalytics{
			TenantID: tenantID,
			Period:   period,
		}
		s.analytics[tenantID] = analytics
	}
	return analytics, nil
}
