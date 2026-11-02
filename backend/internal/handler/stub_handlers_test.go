package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/internal/service/bom"
	"github.com/plastic-chain/backend/internal/service/gamification"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// ---- stub handlers 测试 ----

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

// ADR-025 批次二：Planet 域改为真实规格——真实 PlanetService（无外部依赖）
// + 函数值注入的碳量数据源 + 登录态 user_id。
var testCarbonOf = func(userID uint64) (float64, error) { return 42, nil }

func TestPlanetHandler_ListPlanets(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewPlanetHandler(gamification.NewPlanetService(), testCarbonOf)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("user_id", uint64(1))
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/gamification/planets", nil)
	h.ListPlanets(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "planets")
}

func TestPlanetHandler_GetNextPlanet(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewPlanetHandler(gamification.NewPlanetService(), testCarbonOf)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("user_id", uint64(1))
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/gamification/planets/next", nil)
	h.GetNextPlanet(c)
	assert.Equal(t, http.StatusOK, w.Code)
	// 42kg 累计 → 下一颗是 EARTH（50kg 解锁）
	assert.Contains(t, w.Body.String(), "EARTH")
}

func TestPlanetHandler_CalculateProgress(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewPlanetHandler(gamification.NewPlanetService(), testCarbonOf)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("user_id", uint64(1))
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/gamification/planets/progress", nil)
	h.CalculateProgress(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "progress")
}

// ADR-025 批次二：Task 域改为真实规格——真实 TaskService（静态任务表，无外部依赖）。
func TestTaskHandler_ListActive(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewTaskHandler(gamification.NewTaskService())
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/gamification/tasks", nil)
	h.ListActive(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "tasks")
}

func TestTaskHandler_GetDailyTasks(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewTaskHandler(gamification.NewTaskService())
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/gamification/tasks/daily", nil)
	h.GetDailyTasks(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "DAILY")
}

func TestTaskHandler_GetWeeklyTasks(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewTaskHandler(gamification.NewTaskService())
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/gamification/tasks/weekly", nil)
	h.GetWeeklyTasks(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "WEEKLY")
}

func TestTaskHandler_GetTaskProgress(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewTaskHandler(gamification.NewTaskService())
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("user_id", uint64(1))
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/gamification/tasks/1/progress", nil)
	c.Params = []gin.Param{{Key: "id", Value: "1"}}
	h.GetTaskProgress(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestTaskHandler_UpdateTaskProgress(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewTaskHandler(gamification.NewTaskService())
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("user_id", uint64(1))
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/gamification/tasks/1/progress",
		strings.NewReader(`{"increment":2}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = []gin.Param{{Key: "id", Value: "1"}}
	h.UpdateTaskProgress(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "current")
}

func TestTaskHandler_ClaimReward(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewTaskHandler(gamification.NewTaskService())
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("user_id", uint64(1))
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/gamification/tasks/1/claim", nil)
	c.Params = []gin.Param{{Key: "id", Value: "1"}}
	h.ClaimReward(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

// ---- BatchPassportHandler stub tests ----

// ADR-025 批次二：BatchPassport CRUD 改为真实规格——mock 服务 + 合法入参；
// 原断言为 nil 依赖的 assert-200-for-nothing（ADR-025 §4）。
func TestBatchPassportHandler_ListByOrg(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBatchPassportHandler(&mockBatchPassportService{}, nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/batch-passports?org_id=1", nil)
	h.ListByOrg(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestBatchPassportHandler_Get(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{getResult: &service.BatchPassportView{
		BatchNo: "batch-001", ProductName: "再生PET", Status: "DONE",
	}}
	h := NewBatchPassportHandler(svc, nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/batch-passports/batch-001", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: "batch-001"}}
	h.Get(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "batch-001")
}

func TestBatchPassportHandler_UpdateCompliance_BadRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBatchPassportHandler(nil, nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/batch-passports//compliance", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: ""}}
	h.UpdateCompliance(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestBatchPassportHandler_RegisterDPP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBatchPassportHandler(&mockBatchPassportService{}, nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/open/cert/chain/dpp/register/batch-001", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: "batch-001"}}
	h.RegisterDPP(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "registry_id")
}

func TestBatchPassportHandler_GetDPP_BatchNoRequired(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBatchPassportHandler(nil, nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/batch-passports//dpp", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: ""}}
	h.GetDPP(c)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestBatchPassportHandler_ReadDPPByProductID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{productID: &service.BatchPassportView{
		BatchNo: "batch-001", ProductID: "1234567890123", Status: "DONE",
	}}
	h := NewBatchPassportHandler(svc, nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/open/cert/chain/dpp/product/1234567890123", nil)
	c.Params = []gin.Param{{Key: "product_id", Value: "1234567890123"}}
	h.ReadDPPByProductID(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "batch-001")
}

func TestBatchPassportHandler_SearchDPPs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBatchPassportHandler(&mockBatchPassportService{}, nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/open/cert/chain/dpp/search?org_id=1", nil)
	h.SearchDPPs(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestBatchPassportHandler_ResolveGS1DPP_MissingURI(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBatchPassportHandler(nil, nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/batch-passports/resolve", nil)
	h.ResolveGS1DPP(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestBatchPassportHandler_ResolveGS1DPP_NonHTTPS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBatchPassportHandler(nil, nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/batch-passports/resolve?uri=http://example.com/01/123", nil)
	h.ResolveGS1DPP(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestBatchPassportHandler_VerifyEIDASSeal_MissingFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBatchPassportHandler(nil, nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/batch-passports/verify-eidas", strings.NewReader(`{}`))
	h.VerifyEIDASSeal(c)
	// eidasMgr is nil -> 503 Service Unavailable
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
}

// ADR-025 §4：原断言为「nil 依赖 + 无 batch_no + 期望 200」的 assert-200-for-nothing，
// 任何诚实实现（缺依赖 5xx / 缺参数 400）都无法满足。改为真实规格：
// mock 服务 + 合法输入 + Accept 协商。端到端契约由 contract_r12 的
// TestDPPJSONLDFormat / TestDPPJSONLDFallbackToJSON 覆盖。
func TestBatchPassportHandler_GetDPPJSONLD(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{getResult: &service.BatchPassportView{
		BatchNo: "BATCH-001", ProductName: "再生PET", MaterialType: "PET", Status: "DONE",
	}}
	h := NewBatchPassportHandler(svc, nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/open/cert/chain/dpp/BATCH-001/jsonld", nil)
	c.Request.Header.Set("Accept", "application/ld+json")
	c.Params = []gin.Param{{Key: "batch_no", Value: "BATCH-001"}}
	h.GetDPPJSONLD(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Header().Get("Content-Type"), "application/ld+json")
	assert.Contains(t, w.Body.String(), "dpp:DigitalProductPassport")
}

func TestBatchPassportHandler_GetDPPJSONLD_BatchNoRequired(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBatchPassportHandler(nil, nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/open/cert/chain/dpp//jsonld", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: ""}}
	h.GetDPPJSONLD(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestBatchPassportHandler_VerifyDPP_BatchNoRequired(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBatchPassportHandler(nil, nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/batch-passports//verify", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: ""}}
	h.VerifyDPP(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// ---- DPPResolverHandler tests ----

// ADR-025 §4：原断言「无 URI 输入期望 200」为错误断言（缺参必须 400）。
// 调整为真实规格：紧凑段 + mock 服务 → 200；缺 URI → 400。
func TestDPPResolverHandler_Resolve(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{getResult: &service.BatchPassportView{
		BatchNo: "BATCH-001", ProductID: "1234567890123", Status: "DONE",
	}}
	h := NewDPPResolverHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/open/cert/chain/dpp/resolve/01/1234567890123/10/BATCH-001", nil)
	c.Params = []gin.Param{{Key: "uri", Value: "/01/1234567890123/10/BATCH-001"}}
	h.Resolve(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "BATCH-001")
}

func TestDPPResolverHandler_Resolve_MissingURI(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewDPPResolverHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/open/cert/chain/dpp/resolve/", nil)
	c.Params = []gin.Param{{Key: "uri", Value: "/"}}
	h.Resolve(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// ---- QRHandler tests ----

func TestQRHandler_GenerateBatchQR_BatchNoRequired(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewQRHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/qr/batch//generate", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: ""}}
	h.GenerateBatchQR(c)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

// ADR-025 §4：原断言「nil 依赖 + 无 batch_no/serial 期望 200」为错误断言。
// 调整为真实规格（镜像 GenerateBatchQR 的测试集）：成功 200 png / 缺 serial 400。
func TestQRHandler_GenerateItemQR(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{getResult: &service.BatchPassportView{
		BatchNo: "BATCH-001", ProductID: "1234567890123", Status: "DONE",
	}}
	h := NewQRHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/open/cert/chain/dpp/BATCH-001/qr/item?serial=SN-0001", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: "BATCH-001"}}
	h.GenerateItemQR(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Header().Get("Content-Type"), "image/png")
}

func TestQRHandler_GenerateItemQR_MissingSerial(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockBatchPassportService{getResult: &service.BatchPassportView{
		BatchNo: "BATCH-001", ProductID: "1234567890123", Status: "DONE",
	}}
	h := NewQRHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/open/cert/chain/dpp/BATCH-001/qr/item", nil)
	c.Params = []gin.Param{{Key: "batch_no", Value: "BATCH-001"}}
	h.GenerateItemQR(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// ---- ShareTokenHandler tests ----

// ADR-025 批次三：ShareToken 域改为真实规格——真实 ShareTokenService
// （sqlite 内存库 + 真实仓储）+ carbonOf 函数值注入。
func newShareTokenSvc(t *testing.T) *service.ShareTokenService {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.ShareToken{}))
	return service.NewShareTokenService(repository.NewShareTokenRepository(db))
}

func TestShareTokenHandler_UserCarbon(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := newShareTokenSvc(t)
	token, err := svc.Generate(7, "carbon", 3600)
	require.NoError(t, err)
	h := NewShareTokenHandler(svc, func(userID uint64) (float64, error) { return 88.5, nil })
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/share/carbon/"+token.Token, nil)
	c.Params = []gin.Param{{Key: "token", Value: token.Token}}
	h.UserCarbon(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "88.5")
}

func TestShareTokenHandler_Create(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewShareTokenHandler(newShareTokenSvc(t), func(userID uint64) (float64, error) { return 0, nil })
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("user_id", uint64(7))
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/share-tokens",
		strings.NewReader(`{"scope":"carbon","ttl_seconds":3600}`))
	c.Request.Header.Set("Content-Type", "application/json")
	h.Create(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "token")
}

func TestShareTokenHandler_Revoke(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := newShareTokenSvc(t)
	token, err := svc.Generate(7, "carbon", 3600)
	require.NoError(t, err)
	h := NewShareTokenHandler(svc, nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/admin/share-tokens/"+token.Token, nil)
	c.Params = []gin.Param{{Key: "token", Value: token.Token}}
	h.Revoke(c)
	assert.Equal(t, http.StatusOK, w.Code)
	// 撤销后令牌必须不可再通过校验（负空间断言）
	w2 := httptest.NewRecorder()
	c2, _ := gin.CreateTestContext(w2)
	c2.Request = httptest.NewRequest(http.MethodGet, "/api/v1/share/carbon/"+token.Token, nil)
	c2.Params = []gin.Param{{Key: "token", Value: token.Token}}
	h2 := NewShareTokenHandler(svc, func(userID uint64) (float64, error) { return 88.5, nil })
	h2.UserCarbon(c2)
	assert.Equal(t, http.StatusNotFound, w2.Code)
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

// ---- BOMHandler tests ----

// ADR-025 批次三：BOM 域改为真实规格——真实内存 BOM 服务（bom.NewService()）。
const bomSampleCSV = "item_id,material,quantity,unit\nPET-01,PET,10,kg\nPP-02,PP,5,kg\n"

// saveSampleBOM 保存一份样例 BOM 并返回文档 ID（供 Get/Delete/Compose 用例复用）。
func saveSampleBOM(t *testing.T, svc bom.Service) uint64 {
	t.Helper()
	result, err := svc.ParseCSV([]byte(bomSampleCSV), 1, "循环单元板", "SKU-001")
	require.NoError(t, err)
	require.True(t, result.Success, "样例 CSV 必须可解析: %v", result.Errors)
	doc, err := svc.ValidateAndSave(result, 1, "循环单元板", "SKU-001", "sample.csv", "csv")
	require.NoError(t, err)
	return doc.ID
}

func TestBOMHandler_ParseCSV(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBOMHandler(bom.NewService())
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/bom/parse/csv?product_name=循环单元板",
		strings.NewReader(bomSampleCSV))
	h.ParseCSV(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "PET")
}

func TestBOMHandler_ParseJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBOMHandler(bom.NewService())
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	// 服务端契约：JSON 为 {"items":[...]} 包装形态（见 bom/service.go ParseJSON）
	body := `{"items":[{"item_id":"PET-01","material":"PET","quantity":10,"unit":"kg"}]}`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/bom/parse/json?product_name=循环单元板",
		strings.NewReader(body))
	h.ParseJSON(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "PET")
}

func TestBOMHandler_ValidateAndSaveBOM(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := bom.NewService()
	result, err := svc.ParseCSV([]byte(bomSampleCSV), 1, "循环单元板", "SKU-001")
	require.NoError(t, err)
	payload, err := json.Marshal(map[string]interface{}{
		"result": result, "product_name": "循环单元板", "sku": "SKU-001",
		"source_file": "sample.csv", "source_format": "csv",
	})
	require.NoError(t, err)
	h := NewBOMHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/bom/save", strings.NewReader(string(payload)))
	c.Request.Header.Set("Content-Type", "application/json")
	h.ValidateAndSaveBOM(c)
	assert.Equal(t, http.StatusCreated, w.Code)
	assert.Contains(t, w.Body.String(), "循环单元板")
}

func TestBOMHandler_ValidateBOMItems(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBOMHandler(bom.NewService())
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `[{"item_id":"PET-01","material":"PET","quantity":10,"unit":"kg"}]`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/bom/validate-items", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	h.ValidateBOMItems(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "errors")
}

func TestBOMHandler_ListBOMs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := bom.NewService()
	saveSampleBOM(t, svc)
	h := NewBOMHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/boms?tenant_id=1", nil)
	h.ListBOMs(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "循环单元板")
}

func TestBOMHandler_GetBOM(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := bom.NewService()
	id := saveSampleBOM(t, svc)
	h := NewBOMHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/boms/1", nil)
	c.Params = []gin.Param{{Key: "id", Value: strconv.FormatUint(id, 10)}}
	h.GetBOM(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "循环单元板")
}

func TestBOMHandler_DeleteBOM(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := bom.NewService()
	id := saveSampleBOM(t, svc)
	h := NewBOMHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/admin/boms/1", nil)
	c.Params = []gin.Param{{Key: "id", Value: strconv.FormatUint(id, 10)}}
	h.DeleteBOM(c)
	assert.Equal(t, http.StatusOK, w.Code)
	// 删除后再取必须 404（负空间断言）
	w2 := httptest.NewRecorder()
	c2, _ := gin.CreateTestContext(w2)
	c2.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/boms/1", nil)
	c2.Params = []gin.Param{{Key: "id", Value: strconv.FormatUint(id, 10)}}
	h.GetBOM(c2)
	assert.Equal(t, http.StatusNotFound, w2.Code)
}

func TestBOMHandler_ComputeComposition(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := bom.NewService()
	id := saveSampleBOM(t, svc)
	h := NewBOMHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/boms/1/compose", nil)
	c.Params = []gin.Param{{Key: "id", Value: strconv.FormatUint(id, 10)}}
	h.ComputeComposition(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "material_pcts")
}

func TestBOMHandler_ListCompositions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBOMHandler(bom.NewService())
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/compositions?tenant_id=1", nil)
	h.ListCompositions(c)
	assert.Equal(t, http.StatusOK, w.Code)
}
