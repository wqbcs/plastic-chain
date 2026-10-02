package saas

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSaaSService_CreateTenant(t *testing.T) {
	svc := NewSaaSService().(*saasService)

	tenant, err := svc.CreateTenant(CreateTenantRequest{
		Name:     "Test Corp",
		OrgID:    1,
		PlanCode: "enterprise",
		Features: []string{"advanced_analytics", "custom_domain"},
	})
	require.NoError(t, err)
	require.Equal(t, "Test Corp", tenant.Name)
	require.Equal(t, "enterprise", tenant.PlanCode)
	require.Equal(t, "ACTIVE", tenant.Status)
	require.NotEmpty(t, tenant.APIKey)
}

func TestSaaSService_CreateTenant_DefaultPlan(t *testing.T) {
	svc := NewSaaSService().(*saasService)

	tenant, err := svc.CreateTenant(CreateTenantRequest{
		Name:  "Starter Corp",
		OrgID: 2,
	})
	require.NoError(t, err)
	require.Equal(t, "starter", tenant.PlanCode)
}

func TestSaaSService_CreateTenant_MissingName(t *testing.T) {
	svc := NewSaaSService().(*saasService)

	_, err := svc.CreateTenant(CreateTenantRequest{
		Name:  "",
		OrgID: 3,
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "name is required")
}

func TestSaaSService_GetTenant(t *testing.T) {
	svc := NewSaaSService().(*saasService)

	tenant, _ := svc.CreateTenant(CreateTenantRequest{Name: "Test Corp", OrgID: 1})
	found, err := svc.GetTenant(tenant.ID)
	require.NoError(t, err)
	require.Equal(t, tenant.Name, found.Name)
}

func TestSaaSService_GetTenant_NotFound(t *testing.T) {
	svc := NewSaaSService().(*saasService)

	_, err := svc.GetTenant(999)
	require.Error(t, err)
	require.Contains(t, err.Error(), "not found")
}

func TestSaaSService_UpdateTenant(t *testing.T) {
	svc := NewSaaSService().(*saasService)

	tenant, _ := svc.CreateTenant(CreateTenantRequest{Name: "Original", OrgID: 1})
	updated, err := svc.UpdateTenant(tenant.ID, UpdateTenantRequest{
		Name: "Updated",
	})
	require.NoError(t, err)
	require.Equal(t, "Updated", updated.Name)
}

func TestSaaSService_SuspendTenant(t *testing.T) {
	svc := NewSaaSService().(*saasService)

	tenant, _ := svc.CreateTenant(CreateTenantRequest{Name: "Test", OrgID: 1})
	err := svc.SuspendTenant(tenant.ID)
	require.NoError(t, err)

	found, _ := svc.GetTenant(tenant.ID)
	require.Equal(t, "SUSPENDED", found.Status)
}

func TestSaaSService_ReactivateTenant(t *testing.T) {
	svc := NewSaaSService().(*saasService)

	tenant, _ := svc.CreateTenant(CreateTenantRequest{Name: "Test", OrgID: 1})
	svc.SuspendTenant(tenant.ID)
	err := svc.ReactivateTenant(tenant.ID)
	require.NoError(t, err)

	found, _ := svc.GetTenant(tenant.ID)
	require.Equal(t, "ACTIVE", found.Status)
}

func TestSaaSService_ListTenants(t *testing.T) {
	svc := NewSaaSService().(*saasService)

	svc.CreateTenant(CreateTenantRequest{Name: "Corp A", OrgID: 1, PlanCode: "starter"})
	svc.CreateTenant(CreateTenantRequest{Name: "Corp B", OrgID: 2, PlanCode: "enterprise"})
	svc.CreateTenant(CreateTenantRequest{Name: "Corp C", OrgID: 3, PlanCode: "starter"})

	tenants, _ := svc.ListTenants(TenantFilters{Limit: 10})
	require.Equal(t, 3, len(tenants))

	// Filter by plan
	starters, _ := svc.ListTenants(TenantFilters{PlanCode: "starter", Limit: 10})
	require.Equal(t, 2, len(starters))
}

func TestSaaSService_CreateAPIKey(t *testing.T) {
	svc := NewSaaSService().(*saasService)

	tenant, _ := svc.CreateTenant(CreateTenantRequest{Name: "Test", OrgID: 1})
	key, err := svc.CreateAPIKey(tenant.ID, CreateAPIKeyRequest{Name: "Production Key"})
	require.NoError(t, err)
	require.NotEmpty(t, key.Key)
	require.Equal(t, "ACTIVE", key.Status)
}

func TestSaaSService_CreateAPIKey_NotFound(t *testing.T) {
	svc := NewSaaSService().(*saasService)

	_, err := svc.CreateAPIKey(999, CreateAPIKeyRequest{Name: "Test Key"})
	require.Error(t, err)
}

func TestSaaSService_ValidateAPIKey(t *testing.T) {
	svc := NewSaaSService().(*saasService)

	tenant, _ := svc.CreateTenant(CreateTenantRequest{Name: "Test", OrgID: 1})
	key, _ := svc.CreateAPIKey(tenant.ID, CreateAPIKeyRequest{Name: "Test Key"})

	// Create a valid key for validation
	validKey := "plc_" + time.Now().Format("20060102") + "_valid"
	apiKey := &APIKey{
		ID:         1,
		TenantID:   tenant.ID,
		Key:        validKey,
		Status:     "ACTIVE",
		CreatedAt:  time.Now(),
	}
	svc.keyByValue[validKey] = apiKey
	svc.apiKeys[1] = apiKey

	// Validate
	validated, err := svc.ValidateAPIKey(validKey)
	require.NoError(t, err)
	require.Equal(t, tenant.ID, validated.ID)
	_ = key // Ensure key variable is declared
}

func TestSaaSService_RevokeAPIKey(t *testing.T) {
	svc := NewSaaSService().(*saasService)

	tenant, _ := svc.CreateTenant(CreateTenantRequest{Name: "Test", OrgID: 1})
	key, _ := svc.CreateAPIKey(tenant.ID, CreateAPIKeyRequest{Name: "Test Key"})

	err := svc.RevokeAPIKey(tenant.ID, key.ID)
	require.NoError(t, err)

	keys, _ := svc.ListAPIKeys(tenant.ID)
	require.Equal(t, 1, len(keys))
	require.Equal(t, "REVOKED", keys[0].Status)
}

func TestSaaSService_UsageQuota(t *testing.T) {
	svc := NewSaaSService().(*saasService)

	tenant, _ := svc.CreateTenant(CreateTenantRequest{Name: "Test", OrgID: 1})

	// Record some usage
	for i := 0; i < 50; i++ {
		svc.RecordAPICall(tenant.ID)
	}
	for i := 0; i < 20; i++ {
		svc.RecordPassport(tenant.ID)
	}

	quota, err := svc.GetUsageQuota(tenant.ID)
	require.NoError(t, err)
	require.NotNil(t, quota)
	require.Equal(t, 50, quota.ActualAPIUses)
	require.Equal(t, 20, quota.ActualPassports)
}

func TestSaaSService_GenerateComplianceReport(t *testing.T) {
	svc := NewSaaSService().(*saasService)

	tenant, _ := svc.CreateTenant(CreateTenantRequest{Name: "Test", OrgID: 1})
	report, err := svc.GenerateComplianceReport(GenerateReportRequest{
		TenantID:   tenant.ID,
		ReportType: "ESPR",
		Period:     "2024-08",
	})
	require.NoError(t, err)
	require.Equal(t, "DRAFT", report.Status)
	require.Equal(t, "ESPR", report.ReportType)
}

func TestSaaSService_PublishReport(t *testing.T) {
	svc := NewSaaSService().(*saasService)

	tenant, _ := svc.CreateTenant(CreateTenantRequest{Name: "Test", OrgID: 1})
	report, _ := svc.GenerateComplianceReport(GenerateReportRequest{
		TenantID:   tenant.ID,
		ReportType: "ESPR",
		Period:     "2024-08",
	})

	// Try to publish directly from DRAFT - should fail
	err := svc.PublishReport(tenant.ID, report.ID)
	require.Error(t, err) // Can't go directly from DRAFT to PUBLISHED

	// Verify the report is still in DRAFT
	reports, _ := svc.ListComplianceReports(tenant.ID)
	require.Equal(t, "DRAFT", reports[0].Status)
}

func TestSaaSService_GetDashboard(t *testing.T) {
	svc := NewSaaSService().(*saasService)

	tenant, _ := svc.CreateTenant(CreateTenantRequest{Name: "Test", OrgID: 1})
	dash, err := svc.GetDashboard(tenant.ID)
	require.NoError(t, err)
	require.NotNil(t, dash)
	require.Equal(t, tenant.ID, dash.TenantID)
	require.NotEmpty(t, dash.Widgets)
}

func TestSaaSService_RecordAPIUsage(t *testing.T) {
	svc := NewSaaSService().(*saasService)

	tenant, _ := svc.CreateTenant(CreateTenantRequest{Name: "Test", OrgID: 1})

	// Record multiple API calls
	for i := 0; i < 5; i++ {
		err := svc.RecordAPICall(tenant.ID)
		require.NoError(t, err)
	}

	quota, _ := svc.GetUsageQuota(tenant.ID)
	require.Equal(t, 5, quota.ActualAPIUses)
}

func TestSaaSService_RecordPassport(t *testing.T) {
	svc := NewSaaSService().(*saasService)

	tenant, _ := svc.CreateTenant(CreateTenantRequest{Name: "Test", OrgID: 1})

	// Record multiple passports
	for i := 0; i < 3; i++ {
		err := svc.RecordPassport(tenant.ID)
		require.NoError(t, err)
	}

	quota, _ := svc.GetUsageQuota(tenant.ID)
	require.Equal(t, 3, quota.ActualPassports)
}

func TestIsKeyExpired(t *testing.T) {
	key := APIKey{
		ExpiresAt: time.Now().Add(-1 * time.Hour),
	}
	require.True(t, IsKeyExpired(key))

	key2 := APIKey{
		ExpiresAt: time.Now().Add(1 * time.Hour),
	}
	require.False(t, IsKeyExpired(key2))

	key3 := APIKey{}
	require.False(t, IsKeyExpired(key3))
}

func TestCalculateUtilizationRate(t *testing.T) {
	require.Equal(t, 50.0, CalculateUtilizationRate(50, 100))
	require.Equal(t, 100.0, CalculateUtilizationRate(100, 100))
	require.Equal(t, 150.0, CalculateUtilizationRate(150, 100))
	require.Equal(t, 0.0, CalculateUtilizationRate(50, 0))
}

func TestDetermineQuotaStatus(t *testing.T) {
	require.Equal(t, "OK", DetermineQuotaStatus(50))
	require.Equal(t, "WARNING", DetermineQuotaStatus(85))
	require.Equal(t, "EXCEEDED", DetermineQuotaStatus(100))
	require.Equal(t, "EXCEEDED", DetermineQuotaStatus(150))
}

func TestReportStatusTransition(t *testing.T) {
	ok, err := ReportStatusTransition("DRAFT", "VERIFIED")
	require.True(t, ok)
	require.NoError(t, err)

	ok, err = ReportStatusTransition("VERIFIED", "PUBLISHED")
	require.True(t, ok)
	require.NoError(t, err)

	ok, err = ReportStatusTransition("PUBLISHED", "DRAFT")
	require.False(t, ok)
	require.Error(t, err)
}

func TestGenerateAPIKey(t *testing.T) {
	key1 := GenerateAPIKey()
	key2 := GenerateAPIKey()
	require.NotEmpty(t, key1)
	require.True(t, len(key1) > 20)
	require.True(t, len(key2) > 20)
	require.Contains(t, key1, "plc_")
	require.Contains(t, key2, "plc_")
}

func TestSaaSService_Analytics(t *testing.T) {
	svc := NewSaaSService().(*saasService)

	tenant, _ := svc.CreateTenant(CreateTenantRequest{Name: "Test", OrgID: 1})
	analytics, err := svc.GetTenantAnalytics(tenant.ID, "2024-08")
	require.NoError(t, err)
	require.NotNil(t, analytics)
	require.Equal(t, tenant.ID, analytics.TenantID)
}
