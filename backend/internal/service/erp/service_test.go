// Package erp test suite.
package erp_test

import (
	"testing"

	"github.com/plastic-chain/backend/internal/service/erp"
	"github.com/stretchr/testify/require"
)

func TestCreateAndGetConfig(t *testing.T) {
	svc := erp.NewService()
	cfg, err := svc.CreateConfig(&erp.ERPConfig{
		TenantID: 1,
		Name:     "测试SAP",
		ERPType:  erp.ERPTypeSAP,
		BaseURL:  "https://sap.example.com/api",
		APIKey:   "test-key-123",
	})
	require.NoError(t, err)
	require.NotEmpty(t, cfg.ID)
	require.Equal(t, "测试SAP", cfg.Name)
	require.Equal(t, erp.ERPTypeSAP, cfg.ERPType)

	got, err := svc.GetConfig(cfg.ID)
	require.NoError(t, err)
	require.Equal(t, cfg.ID, got.ID)
	require.Equal(t, got.APIKey, "test-key-123")
}

func TestListConfigs(t *testing.T) {
	svc := erp.NewService()
	svc.CreateConfig(&erp.ERPConfig{TenantID: 1, Name: "SAP1", ERPType: erp.ERPTypeSAP})
	svc.CreateConfig(&erp.ERPConfig{TenantID: 1, Name: "Oracle1", ERPType: erp.ERPTypeOracle})
	svc.CreateConfig(&erp.ERPConfig{TenantID: 2, Name: "SAP2", ERPType: erp.ERPTypeSAP})

	configs, err := svc.ListConfigs(1)
	require.NoError(t, err)
	require.Len(t, configs, 2)
}

func TestUpdateConfig(t *testing.T) {
	svc := erp.NewService()
	cfg, _ := svc.CreateConfig(&erp.ERPConfig{TenantID: 1, Name: "Old", ERPType: erp.ERPTypeSAP})
	updated, err := svc.UpdateConfig(cfg.ID, map[string]interface{}{"name": "New", "status": "active"})
	require.NoError(t, err)
	require.Equal(t, "New", updated.Name)
	require.Equal(t, "active", updated.Status)
}

func TestDeleteConfig(t *testing.T) {
	svc := erp.NewService()
	cfg, _ := svc.CreateConfig(&erp.ERPConfig{TenantID: 1, Name: "Del", ERPType: erp.ERPTypeSAP})
	err := svc.DeleteConfig(cfg.ID)
	require.NoError(t, err)
	_, err = svc.GetConfig(cfg.ID)
	require.Error(t, err)
}

func TestTestConnection(t *testing.T) {
	svc := erp.NewService()
	cfg, _ := svc.CreateConfig(&erp.ERPConfig{TenantID: 1, BaseURL: "https://sap.example.com", Status: "active"})

	ok, msg, err := svc.TestConnection(cfg.ID)
	require.NoError(t, err)
	require.True(t, ok)
	require.Contains(t, msg, "成功")
}

func TestTestConnectionInactive(t *testing.T) {
	svc := erp.NewService()
	cfg, _ := svc.CreateConfig(&erp.ERPConfig{TenantID: 1, BaseURL: "https://sap.example.com", Status: "inactive"})

	ok, msg, err := svc.TestConnection(cfg.ID)
	require.NoError(t, err)
	require.False(t, ok)
	require.Contains(t, msg, "inactive")
}

func TestSyncSuppliers(t *testing.T) {
	svc := erp.NewService()
	cfg, _ := svc.CreateConfig(&erp.ERPConfig{TenantID: 1, Name: "SAP", ERPType: erp.ERPTypeSAP, BaseURL: "https://sap.example.com", Status: "active"})

	result, err := svc.SyncSuppliers(cfg.ID)
	require.NoError(t, err)
	require.Equal(t, "success", result.Status)
	require.Greater(t, result.RecordsSynced, 0)
	require.NotNil(t, result.CompletedAt)
	require.GreaterOrEqual(t, result.CompletedAt.Unix(), result.StartedAt.Unix())
}

func TestSyncBOMs(t *testing.T) {
	svc := erp.NewService()
	cfg, _ := svc.CreateConfig(&erp.ERPConfig{TenantID: 1, Name: "SAP", ERPType: erp.ERPTypeSAP, BaseURL: "https://sap.example.com", Status: "active"})

	result, err := svc.SyncBOMs(cfg.ID)
	require.NoError(t, err)
	require.Equal(t, "success", result.Status)
	require.Equal(t, 25, result.RecordsSynced)
}

func TestSyncCertifications(t *testing.T) {
	svc := erp.NewService()
	cfg, _ := svc.CreateConfig(&erp.ERPConfig{TenantID: 1, Name: "SAP", ERPType: erp.ERPTypeSAP, BaseURL: "https://sap.example.com", Status: "active"})

	result, err := svc.SyncCertifications(cfg.ID)
	require.NoError(t, err)
	require.Greater(t, result.RecordsSynced, 0)
	require.GreaterOrEqual(t, result.RecordsFailed, 0)
}

func TestSyncNotFound(t *testing.T) {
	svc := erp.NewService()
	_, err := svc.SyncSuppliers(9999)
	require.Error(t, err)
}

func TestGetSyncResult(t *testing.T) {
	svc := erp.NewService()
	cfg, _ := svc.CreateConfig(&erp.ERPConfig{TenantID: 1, Name: "SAP", ERPType: erp.ERPTypeSAP, BaseURL: "https://sap.example.com", Status: "active"})
	result, _ := svc.SyncSuppliers(cfg.ID)

	got, err := svc.GetSyncResult(result.ID)
	require.NoError(t, err)
	require.Equal(t, result.ID, got.ID)
	require.Equal(t, got.Status, "success")
}

func TestListSyncResults(t *testing.T) {
	svc := erp.NewService()
	cfg, _ := svc.CreateConfig(&erp.ERPConfig{TenantID: 1, Name: "SAP", ERPType: erp.ERPTypeSAP, BaseURL: "https://sap.example.com", Status: "active"})
	svc.SyncSuppliers(cfg.ID)
	svc.SyncBOMs(cfg.ID)
	svc.CreateConfig(&erp.ERPConfig{TenantID: 2, Name: "Oracle", ERPType: erp.ERPTypeOracle, BaseURL: "https://oracle.example.com", Status: "active"})
	svc.SyncSuppliers(2)

	results, total, _ := svc.ListSyncResults(1, 1, 10)
	require.Equal(t, 2, total)
	require.Len(t, results, 2)

	results2, total2, _ := svc.ListSyncResults(2, 1, 10)
	require.Equal(t, 1, total2)
	require.Len(t, results2, 1)
}

func TestGetSyncHistory(t *testing.T) {
	svc := erp.NewService()
	cfg, _ := svc.CreateConfig(&erp.ERPConfig{TenantID: 1, Name: "SAP", ERPType: erp.ERPTypeSAP, BaseURL: "https://sap.example.com", Status: "active"})
	svc.SyncSuppliers(cfg.ID)
	svc.SyncBOMs(cfg.ID)

	hist, err := svc.GetSyncHistory(cfg.ID, "")
	require.NoError(t, err)
	require.Len(t, hist, 2)

	histSupplier, err := svc.GetSyncHistory(cfg.ID, "supplier")
	require.NoError(t, err)
	require.Len(t, histSupplier, 1)
	require.Equal(t, "supplier", histSupplier[0].SyncType)
}

func TestFetchSuppliersFromERP(t *testing.T) {
	svc := erp.NewService()
	cfg, _ := svc.CreateConfig(&erp.ERPConfig{TenantID: 1, Name: "SAP", ERPType: erp.ERPTypeSAP, BaseURL: "https://sap.example.com", Status: "active"})

	records, err := svc.FetchSuppliersFromERP(cfg.ID)
	require.NoError(t, err)
	require.Len(t, records, 2)
	require.Equal(t, "ERP-S001", records[0].ExternalID)
}

func TestFetchBOMsFromERP(t *testing.T) {
	svc := erp.NewService()
	cfg, _ := svc.CreateConfig(&erp.ERPConfig{TenantID: 1, Name: "SAP", ERPType: erp.ERPTypeSAP, BaseURL: "https://sap.example.com", Status: "active"})

	records, err := svc.FetchBOMsFromERP(cfg.ID)
	require.NoError(t, err)
	require.Len(t, records, 1)
	require.Equal(t, "BOM-001", records[0].ExternalID)
	require.Len(t, records[0].Items, 2)
}

func TestFetchSuppliersNoBaseURL(t *testing.T) {
	svc := erp.NewService()
	cfg, _ := svc.CreateConfig(&erp.ERPConfig{TenantID: 1, Name: "NoURL", ERPType: erp.ERPTypeGeneric})

	_, err := svc.FetchSuppliersFromERP(cfg.ID)
	require.Error(t, err)
	require.Contains(t, err.Error(), "base_url")
}
