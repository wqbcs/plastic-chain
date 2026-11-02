package handler

// pending_handlers 的「声明式未开放」契约测试（ADR-025 B 通道）。
// 由原 stub_handlers_test.go 按域拆分而来（纯机械移动，零行为变化）。
import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

// ---- pending handlers（声明式未开放端点）测试 ----

// assertNotImplemented501 断言 B 通道「明确未开放」契约（ADR-025 §4）：
// HTTP 501 + 机器可读码 5100 + 端点自报家门（response.NotImplemented 的既定形态）。
// 它不是「删测试」也不是「放宽」——它验证的是端点当前真实的、诚实的未开放语义。
func assertNotImplemented501(t *testing.T, w *httptest.ResponseRecorder, endpoint string) {
	t.Helper()
	assert.Equal(t, http.StatusNotImplemented, w.Code)
	assert.Contains(t, w.Body.String(), "\"code\":5100")
	assert.Contains(t, w.Body.String(), endpoint)
}

func TestCarbonHub_ListPlatforms(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewCarbonHubHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/carbon-hub/platforms", nil)
	h.ListPlatforms(c)
	assertNotImplemented501(t, w, "CarbonHubHandler.ListPlatforms")
}

func TestCarbonHub_GetMethodology(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewCarbonHubHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/carbon-hub/methodology", nil)
	h.GetMethodology(c)
	assertNotImplemented501(t, w, "CarbonHubHandler.GetMethodology")
}

// ---- SaaSHandler tests ----

func TestSaaSHandler_CreateTenant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/saas/tenants", nil)
	h.CreateTenant(c)
	assertNotImplemented501(t, w, "SaaSHandler.CreateTenant")
}

func TestSaaSHandler_ListTenants(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/saas/tenants", nil)
	h.ListTenants(c)
	assertNotImplemented501(t, w, "SaaSHandler.ListTenants")
}

func TestSaaSHandler_GetTenant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/saas/tenants/1", nil)
	h.GetTenant(c)
	assertNotImplemented501(t, w, "SaaSHandler.GetTenant")
}

func TestSaaSHandler_UpdateTenant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/saas/tenants/1", nil)
	h.UpdateTenant(c)
	assertNotImplemented501(t, w, "SaaSHandler.UpdateTenant")
}

func TestSaaSHandler_SuspendTenant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/saas/tenants/1/suspend", nil)
	h.SuspendTenant(c)
	assertNotImplemented501(t, w, "SaaSHandler.SuspendTenant")
}

func TestSaaSHandler_ReactivateTenant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/saas/tenants/1/reactivate", nil)
	h.ReactivateTenant(c)
	assertNotImplemented501(t, w, "SaaSHandler.ReactivateTenant")
}

func TestSaaSHandler_GetDashboard(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/saas/tenants/1/dashboard", nil)
	h.GetDashboard(c)
	assertNotImplemented501(t, w, "SaaSHandler.GetDashboard")
}

func TestSaaSHandler_ListWidgets(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/saas/tenants/1/widgets", nil)
	h.ListWidgets(c)
	assertNotImplemented501(t, w, "SaaSHandler.ListWidgets")
}

func TestSaaSHandler_CreateAPIKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/saas/tenants/1/api-keys", nil)
	h.CreateAPIKey(c)
	assertNotImplemented501(t, w, "SaaSHandler.CreateAPIKey")
}

func TestSaaSHandler_ListAPIKeys(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/saas/tenants/1/api-keys", nil)
	h.ListAPIKeys(c)
	assertNotImplemented501(t, w, "SaaSHandler.ListAPIKeys")
}

func TestSaaSHandler_RevokeAPIKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/saas/tenants/1/api-keys/1", nil)
	h.RevokeAPIKey(c)
	assertNotImplemented501(t, w, "SaaSHandler.RevokeAPIKey")
}

func TestSaaSHandler_GetUsageQuota(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/saas/tenants/1/usage-quota", nil)
	h.GetUsageQuota(c)
	assertNotImplemented501(t, w, "SaaSHandler.GetUsageQuota")
}

func TestSaaSHandler_GenerateComplianceReport(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/saas/tenants/1/compliance-reports", nil)
	h.GenerateComplianceReport(c)
	assertNotImplemented501(t, w, "SaaSHandler.GenerateComplianceReport")
}

func TestSaaSHandler_ListComplianceReports(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/saas/tenants/1/compliance-reports", nil)
	h.ListComplianceReports(c)
	assertNotImplemented501(t, w, "SaaSHandler.ListComplianceReports")
}

func TestSaaSHandler_PublishReport(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/saas/tenants/1/compliance-reports/1/publish", nil)
	h.PublishReport(c)
	assertNotImplemented501(t, w, "SaaSHandler.PublishReport")
}

func TestSaaSHandler_GetTenantAnalytics(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/saas/tenants/1/analytics", nil)
	h.GetTenantAnalytics(c)
	assertNotImplemented501(t, w, "SaaSHandler.GetTenantAnalytics")
}

func TestSaaSHandler_ValidateAPIKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/saas/validate-api-key", nil)
	h.ValidateAPIKey(c)
	assertNotImplemented501(t, w, "SaaSHandler.ValidateAPIKey")
}

// ---- SupplierHandler tests ----

func TestSupplierHandler_ListSuppliers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/suppliers", nil)
	h.ListSuppliers(c)
	assertNotImplemented501(t, w, "SupplierHandler.ListSuppliers")
}

func TestSupplierHandler_GetSupplier(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/suppliers/1", nil)
	h.GetSupplier(c)
	assertNotImplemented501(t, w, "SupplierHandler.GetSupplier")
}

func TestSupplierHandler_CreateSupplier(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/suppliers", nil)
	h.CreateSupplier(c)
	assertNotImplemented501(t, w, "SupplierHandler.CreateSupplier")
}

func TestSupplierHandler_UpdateSupplier(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/admin/suppliers/1", nil)
	h.UpdateSupplier(c)
	assertNotImplemented501(t, w, "SupplierHandler.UpdateSupplier")
}

func TestSupplierHandler_DeleteSupplier(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/admin/suppliers/1", nil)
	h.DeleteSupplier(c)
	assertNotImplemented501(t, w, "SupplierHandler.DeleteSupplier")
}

func TestSupplierHandler_GetDataQualityScore(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/suppliers/1/quality-score", nil)
	h.GetSupplierDataQualityScore(c)
	// 注意：该桩自报端点名是 GetSupplierDataQualityScore（多一个 Supplier 中缀），
	// 与 Go 方法名不一致——以端点实际自报为准。
	assertNotImplemented501(t, w, "SupplierHandler.GetSupplierDataQualityScore")
}

func TestSupplierHandler_CreateTemplate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/suppliers/templates", nil)
	h.CreateTemplate(c)
	assertNotImplemented501(t, w, "SupplierHandler.CreateTemplate")
}

func TestSupplierHandler_ListTemplates(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/suppliers/templates", nil)
	h.ListTemplates(c)
	assertNotImplemented501(t, w, "SupplierHandler.ListTemplates")
}

func TestSupplierHandler_SetDefaultTemplate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/suppliers/templates/1/default", nil)
	h.SetDefaultTemplate(c)
	assertNotImplemented501(t, w, "SupplierHandler.SetDefaultTemplate")
}

func TestSupplierHandler_CreateDataRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/suppliers/data-requests", nil)
	h.CreateDataRequest(c)
	assertNotImplemented501(t, w, "SupplierHandler.CreateDataRequest")
}

func TestSupplierHandler_ListDataRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/suppliers/data-requests", nil)
	h.ListDataRequests(c)
	assertNotImplemented501(t, w, "SupplierHandler.ListDataRequests")
}

func TestSupplierHandler_GetDataRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/suppliers/data-requests/1", nil)
	h.GetDataRequest(c)
	assertNotImplemented501(t, w, "SupplierHandler.GetDataRequest")
}

func TestSupplierHandler_ExpireOldDataRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/suppliers/data-requests/expire-old", nil)
	h.ExpireOldDataRequests(c)
	assertNotImplemented501(t, w, "SupplierHandler.ExpireOldDataRequests")
}

func TestSupplierHandler_SubmitData(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/suppliers/data", nil)
	h.SubmitData(c)
	assertNotImplemented501(t, w, "SupplierHandler.SubmitData")
}

func TestSupplierHandler_ListSubmissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/suppliers/submissions", nil)
	h.ListSubmissions(c)
	assertNotImplemented501(t, w, "SupplierHandler.ListSubmissions")
}

func TestSupplierHandler_GetSubmission(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/suppliers/submissions/1", nil)
	h.GetSubmission(c)
	assertNotImplemented501(t, w, "SupplierHandler.GetSubmission")
}

func TestSupplierHandler_ValidateSubmission(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/suppliers/submissions/1/validate", nil)
	h.ValidateSubmission(c)
	assertNotImplemented501(t, w, "SupplierHandler.ValidateSubmission")
}

func TestSupplierHandler_RejectSubmission(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/suppliers/submissions/1/reject", nil)
	h.RejectSubmission(c)
	assertNotImplemented501(t, w, "SupplierHandler.RejectSubmission")
}

func TestSupplierHandler_CreateValidationRule(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/suppliers/validation-rules", nil)
	h.CreateValidationRule(c)
	assertNotImplemented501(t, w, "SupplierHandler.CreateValidationRule")
}

func TestSupplierHandler_ListValidationRules(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/suppliers/validation-rules", nil)
	h.ListValidationRules(c)
	assertNotImplemented501(t, w, "SupplierHandler.ListValidationRules")
}

func TestSupplierHandler_GetSubmissionStats(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/suppliers/submissions/stats", nil)
	h.GetSubmissionStats(c)
	assertNotImplemented501(t, w, "SupplierHandler.GetSubmissionStats")
}

// ---- ERPHandler tests ----

func TestERPHandler_CreateConfig(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/erp/configs", nil)
	h.CreateConfig(c)
	assertNotImplemented501(t, w, "ERPHandler.CreateConfig")
}

func TestERPHandler_ListConfigs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/erp/configs", nil)
	h.ListConfigs(c)
	assertNotImplemented501(t, w, "ERPHandler.ListConfigs")
}

func TestERPHandler_GetConfig(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/erp/configs/1", nil)
	h.GetConfig(c)
	assertNotImplemented501(t, w, "ERPHandler.GetConfig")
}

func TestERPHandler_UpdateConfig(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/admin/erp/configs/1", nil)
	h.UpdateConfig(c)
	assertNotImplemented501(t, w, "ERPHandler.UpdateConfig")
}

func TestERPHandler_DeleteConfig(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/admin/erp/configs/1", nil)
	h.DeleteConfig(c)
	assertNotImplemented501(t, w, "ERPHandler.DeleteConfig")
}

func TestERPHandler_TestConnection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/erp/configs/1/test", nil)
	h.TestConnection(c)
	assertNotImplemented501(t, w, "ERPHandler.TestConnection")
}

func TestERPHandler_SyncSuppliers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/erp/sync/suppliers", nil)
	h.SyncSuppliers(c)
	assertNotImplemented501(t, w, "ERPHandler.SyncSuppliers")
}

func TestERPHandler_SyncBOMs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/erp/sync/boms", nil)
	h.SyncBOMs(c)
	assertNotImplemented501(t, w, "ERPHandler.SyncBOMs")
}

func TestERPHandler_SyncCertifications(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/erp/sync/certifications", nil)
	h.SyncCertifications(c)
	assertNotImplemented501(t, w, "ERPHandler.SyncCertifications")
}

func TestERPHandler_ListSyncResults(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/erp/sync/results", nil)
	h.ListSyncResults(c)
	assertNotImplemented501(t, w, "ERPHandler.ListSyncResults")
}

func TestERPHandler_GetSyncResult(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/erp/sync/results/1", nil)
	h.GetSyncResult(c)
	assertNotImplemented501(t, w, "ERPHandler.GetSyncResult")
}

func TestERPHandler_GetSyncHistory(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/erp/sync/history", nil)
	h.GetSyncHistory(c)
	assertNotImplemented501(t, w, "ERPHandler.GetSyncHistory")
}

func TestERPHandler_FetchSuppliersFromERP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/erp/suppliers", nil)
	h.FetchSuppliersFromERP(c)
	assertNotImplemented501(t, w, "ERPHandler.FetchSuppliersFromERP")
}

func TestERPHandler_FetchBOMsFromERP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/erp/boms", nil)
	h.FetchBOMsFromERP(c)
	assertNotImplemented501(t, w, "ERPHandler.FetchBOMsFromERP")
}
