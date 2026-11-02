package handler

// pending_handlers.go —— 声明式「未开放」端点（501 + 机器可读码）。
//
// 这些 handler 是有意保留的「明确未开放」面（ADR-025 B 通道）：
// 有业务前景但非当前焦点，诚实形态是 501，而不是 200 空数据或假装实现。
// 对应的测试以 assertNotImplemented501 锁定该语义（pending_handlers_test.go）。
// 本文件由原 stub_handlers.go 的 CarbonHub/SaaS/Supplier/ERP 四组桩合并而来
// （纯机械移动，零行为变化）。
import (
	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/service/erp"
	"github.com/plastic-chain/backend/internal/service/saas"
	"github.com/plastic-chain/backend/internal/service/supplier"
	"github.com/plastic-chain/backend/pkg/carbonhub"
	"github.com/plastic-chain/backend/pkg/response"
)

// CarbonHubHandler manages carbon hub integrations.
type CarbonHubHandler struct {
	svc carbonhub.CarbonHubService
}

// NewCarbonHubHandler creates a new CarbonHubHandler.
func NewCarbonHubHandler(svc carbonhub.CarbonHubService) *CarbonHubHandler {
	return &CarbonHubHandler{svc: svc}
}

func (h *CarbonHubHandler) ListPlatforms(c *gin.Context) {
	response.NotImplemented(c, "CarbonHubHandler.ListPlatforms")
}
func (h *CarbonHubHandler) GetMethodology(c *gin.Context) {
	response.NotImplemented(c, "CarbonHubHandler.GetMethodology")
}

// SaaSHandler manages SaaS functionality.
type SaaSHandler struct {
	svc saas.SaaSService
}

// NewSaaSHandler creates a new SaaSHandler.
func NewSaaSHandler(svc saas.SaaSService) *SaaSHandler {
	return &SaaSHandler{svc: svc}
}

func (h *SaaSHandler) CreateTenant(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.CreateTenant")
}
func (h *SaaSHandler) ListTenants(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.ListTenants")
}
func (h *SaaSHandler) GetTenant(c *gin.Context) { response.NotImplemented(c, "SaaSHandler.GetTenant") }
func (h *SaaSHandler) UpdateTenant(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.UpdateTenant")
}
func (h *SaaSHandler) SuspendTenant(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.SuspendTenant")
}
func (h *SaaSHandler) ReactivateTenant(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.ReactivateTenant")
}
func (h *SaaSHandler) GetDashboard(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.GetDashboard")
}
func (h *SaaSHandler) ListWidgets(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.ListWidgets")
}
func (h *SaaSHandler) CreateAPIKey(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.CreateAPIKey")
}
func (h *SaaSHandler) ListAPIKeys(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.ListAPIKeys")
}
func (h *SaaSHandler) RevokeAPIKey(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.RevokeAPIKey")
}
func (h *SaaSHandler) GetUsageQuota(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.GetUsageQuota")
}
func (h *SaaSHandler) GenerateComplianceReport(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.GenerateComplianceReport")
}
func (h *SaaSHandler) ListComplianceReports(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.ListComplianceReports")
}
func (h *SaaSHandler) PublishReport(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.PublishReport")
}
func (h *SaaSHandler) GetTenantAnalytics(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.GetTenantAnalytics")
}
func (h *SaaSHandler) ValidateAPIKey(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.ValidateAPIKey")
}

// SupplierHandler manages suppliers.
type SupplierHandler struct {
	svc supplier.Service
}

// NewSupplierHandler creates a new SupplierHandler.
func NewSupplierHandler(svc supplier.Service) *SupplierHandler {
	return &SupplierHandler{svc: svc}
}

func (h *SupplierHandler) ListSuppliers(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.ListSuppliers")
}
func (h *SupplierHandler) GetSupplier(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.GetSupplier")
}
func (h *SupplierHandler) CreateSupplier(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.CreateSupplier")
}
func (h *SupplierHandler) UpdateSupplier(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.UpdateSupplier")
}
func (h *SupplierHandler) DeleteSupplier(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.DeleteSupplier")
}
func (h *SupplierHandler) GetSupplierDataQualityScore(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.GetSupplierDataQualityScore")
}
func (h *SupplierHandler) CreateTemplate(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.CreateTemplate")
}
func (h *SupplierHandler) ListTemplates(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.ListTemplates")
}
func (h *SupplierHandler) SetDefaultTemplate(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.SetDefaultTemplate")
}
func (h *SupplierHandler) CreateDataRequest(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.CreateDataRequest")
}
func (h *SupplierHandler) ListDataRequests(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.ListDataRequests")
}
func (h *SupplierHandler) GetDataRequest(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.GetDataRequest")
}
func (h *SupplierHandler) ExpireOldDataRequests(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.ExpireOldDataRequests")
}
func (h *SupplierHandler) SubmitData(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.SubmitData")
}
func (h *SupplierHandler) ListSubmissions(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.ListSubmissions")
}
func (h *SupplierHandler) GetSubmission(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.GetSubmission")
}
func (h *SupplierHandler) ValidateSubmission(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.ValidateSubmission")
}
func (h *SupplierHandler) RejectSubmission(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.RejectSubmission")
}
func (h *SupplierHandler) CreateValidationRule(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.CreateValidationRule")
}
func (h *SupplierHandler) ListValidationRules(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.ListValidationRules")
}
func (h *SupplierHandler) GetSubmissionStats(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.GetSubmissionStats")
}

// ERPHandler manages ERP integrations.
type ERPHandler struct {
	svc erp.Service
}

// NewERPHandler creates a new ERPHandler.
func NewERPHandler(svc erp.Service) *ERPHandler {
	return &ERPHandler{svc: svc}
}

func (h *ERPHandler) CreateConfig(c *gin.Context) {
	response.NotImplemented(c, "ERPHandler.CreateConfig")
}
func (h *ERPHandler) ListConfigs(c *gin.Context) {
	response.NotImplemented(c, "ERPHandler.ListConfigs")
}
func (h *ERPHandler) GetConfig(c *gin.Context) { response.NotImplemented(c, "ERPHandler.GetConfig") }
func (h *ERPHandler) UpdateConfig(c *gin.Context) {
	response.NotImplemented(c, "ERPHandler.UpdateConfig")
}
func (h *ERPHandler) DeleteConfig(c *gin.Context) {
	response.NotImplemented(c, "ERPHandler.DeleteConfig")
}
func (h *ERPHandler) TestConnection(c *gin.Context) {
	response.NotImplemented(c, "ERPHandler.TestConnection")
}
func (h *ERPHandler) SyncSuppliers(c *gin.Context) {
	response.NotImplemented(c, "ERPHandler.SyncSuppliers")
}
func (h *ERPHandler) SyncBOMs(c *gin.Context) { response.NotImplemented(c, "ERPHandler.SyncBOMs") }
func (h *ERPHandler) SyncCertifications(c *gin.Context) {
	response.NotImplemented(c, "ERPHandler.SyncCertifications")
}
func (h *ERPHandler) ListSyncResults(c *gin.Context) {
	response.NotImplemented(c, "ERPHandler.ListSyncResults")
}
func (h *ERPHandler) GetSyncResult(c *gin.Context) {
	response.NotImplemented(c, "ERPHandler.GetSyncResult")
}
func (h *ERPHandler) GetSyncHistory(c *gin.Context) {
	response.NotImplemented(c, "ERPHandler.GetSyncHistory")
}
func (h *ERPHandler) FetchSuppliersFromERP(c *gin.Context) {
	response.NotImplemented(c, "ERPHandler.FetchSuppliersFromERP")
}
func (h *ERPHandler) FetchBOMsFromERP(c *gin.Context) {
	response.NotImplemented(c, "ERPHandler.FetchBOMsFromERP")
}
