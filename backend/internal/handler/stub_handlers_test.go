package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/internal/service/gamification"
	"github.com/stretchr/testify/assert"
)

// ---- stub handlers 测试 ----

func TestCarbonHub_ListPlatforms(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewCarbonHubHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/carbon-hub/platforms", nil)
	h.ListPlatforms(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestCarbonHub_GetMethodology(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewCarbonHubHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/carbon-hub/methodology", nil)
	h.GetMethodology(c)
	assert.Equal(t, http.StatusOK, w.Code)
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

func TestShareTokenHandler_UserCarbon(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewShareTokenHandler(nil, nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/share-token/carbon", nil)
	h.UserCarbon(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestShareTokenHandler_Create(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewShareTokenHandler(nil, nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/share-token", nil)
	h.Create(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestShareTokenHandler_Revoke(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewShareTokenHandler(nil, nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/share-token/1", nil)
	h.Revoke(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

// ---- ScenarioHandler tests ----

func TestScenarioHandler_ListScenarios(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewScenarioHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/gamification/scenarios", nil)
	h.ListScenarios(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestScenarioHandler_GetActivities(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewScenarioHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/gamification/scenarios/1/activities", nil)
	h.GetActivities(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestScenarioHandler_RecordActivity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewScenarioHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/gamification/scenarios/1/activity", nil)
	h.RecordActivity(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestScenarioHandler_GetProgress(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewScenarioHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/gamification/scenarios/1/progress", nil)
	h.GetProgress(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestScenarioHandler_GetLeaderboard(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewScenarioHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/gamification/scenarios/1/leaderboard", nil)
	h.GetLeaderboard(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

// ---- CarbonAssetHandler tests ----

func TestCarbonAssetHandler_ListCredits(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewCarbonAssetHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/carbon-assets/credits", nil)
	h.ListCredits(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestCarbonAssetHandler_CreateCredit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewCarbonAssetHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/carbon-assets/credits", nil)
	h.CreateCredit(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestCarbonAssetHandler_AllocateQuota(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewCarbonAssetHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/carbon-assets/quota/allocate", nil)
	h.AllocateQuota(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestCarbonAssetHandler_UseQuota(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewCarbonAssetHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/carbon-assets/quota/use", nil)
	h.UseQuota(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestCarbonAssetHandler_ListTransactions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewCarbonAssetHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/carbon-assets/transactions", nil)
	h.ListTransactions(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestCarbonAssetHandler_GenerateReport(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewCarbonAssetHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/carbon-assets/reports/generate", nil)
	h.GenerateReport(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestCarbonAssetHandler_ListReports(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewCarbonAssetHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/carbon-assets/reports", nil)
	h.ListReports(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestCarbonAssetHandler_GetStats(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewCarbonAssetHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/carbon-assets/stats", nil)
	h.GetStats(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestCarbonAssetHandler_GetAccount(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewCarbonAssetHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/carbon-assets/account", nil)
	h.GetAccount(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

// ---- MarketplaceHandler tests ----

func TestMarketplaceHandler_ListTokens(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewMarketplaceHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/marketplace/tokens", nil)
	h.ListTokens(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestMarketplaceHandler_GetToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewMarketplaceHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/marketplace/tokens/1", nil)
	h.GetToken(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestMarketplaceHandler_MintToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewMarketplaceHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/marketplace/tokens/mint", nil)
	h.MintToken(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestMarketplaceHandler_ListOrders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewMarketplaceHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/marketplace/orders", nil)
	h.ListOrders(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestMarketplaceHandler_GetOrder(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewMarketplaceHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/marketplace/orders/1", nil)
	h.GetOrder(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestMarketplaceHandler_CreateOrder(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewMarketplaceHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/marketplace/orders", nil)
	h.CreateOrder(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestMarketplaceHandler_ModifyOrder(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewMarketplaceHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/marketplace/orders/1", nil)
	h.ModifyOrder(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestMarketplaceHandler_CancelOrder(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewMarketplaceHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/marketplace/orders/1", nil)
	h.CancelOrder(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestMarketplaceHandler_FillOrder(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewMarketplaceHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/marketplace/orders/1/fill", nil)
	h.FillOrder(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestMarketplaceHandler_ListTrades(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewMarketplaceHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/marketplace/trades", nil)
	h.ListTrades(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestMarketplaceHandler_GetPriceDiscovery(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewMarketplaceHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/marketplace/price-discovery", nil)
	h.GetPriceDiscovery(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestMarketplaceHandler_GetPriceHistory(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewMarketplaceHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/marketplace/price-history", nil)
	h.GetPriceHistory(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestMarketplaceHandler_GetFeeStructure(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewMarketplaceHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/marketplace/fee-structure", nil)
	h.GetFeeStructure(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestMarketplaceHandler_GetAuditLogs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewMarketplaceHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/marketplace/audit-logs", nil)
	h.GetAuditLogs(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

// ---- SaaSHandler tests ----

func TestSaaSHandler_CreateTenant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/saas/tenants", nil)
	h.CreateTenant(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSaaSHandler_ListTenants(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/saas/tenants", nil)
	h.ListTenants(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSaaSHandler_GetTenant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/saas/tenants/1", nil)
	h.GetTenant(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSaaSHandler_UpdateTenant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/saas/tenants/1", nil)
	h.UpdateTenant(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSaaSHandler_SuspendTenant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/saas/tenants/1/suspend", nil)
	h.SuspendTenant(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSaaSHandler_ReactivateTenant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/saas/tenants/1/reactivate", nil)
	h.ReactivateTenant(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSaaSHandler_GetDashboard(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/saas/tenants/1/dashboard", nil)
	h.GetDashboard(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSaaSHandler_ListWidgets(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/saas/tenants/1/widgets", nil)
	h.ListWidgets(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSaaSHandler_CreateAPIKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/saas/tenants/1/api-keys", nil)
	h.CreateAPIKey(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSaaSHandler_ListAPIKeys(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/saas/tenants/1/api-keys", nil)
	h.ListAPIKeys(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSaaSHandler_RevokeAPIKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/saas/tenants/1/api-keys/1", nil)
	h.RevokeAPIKey(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSaaSHandler_GetUsageQuota(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/saas/tenants/1/usage-quota", nil)
	h.GetUsageQuota(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSaaSHandler_GenerateComplianceReport(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/saas/tenants/1/compliance-reports", nil)
	h.GenerateComplianceReport(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSaaSHandler_ListComplianceReports(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/saas/tenants/1/compliance-reports", nil)
	h.ListComplianceReports(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSaaSHandler_PublishReport(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/saas/tenants/1/compliance-reports/1/publish", nil)
	h.PublishReport(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSaaSHandler_GetTenantAnalytics(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/saas/tenants/1/analytics", nil)
	h.GetTenantAnalytics(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSaaSHandler_ValidateAPIKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSaaSHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/saas/validate-api-key", nil)
	h.ValidateAPIKey(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

// ---- SupplierHandler tests ----

func TestSupplierHandler_ListSuppliers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/suppliers", nil)
	h.ListSuppliers(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSupplierHandler_GetSupplier(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/suppliers/1", nil)
	h.GetSupplier(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSupplierHandler_CreateSupplier(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/suppliers", nil)
	h.CreateSupplier(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSupplierHandler_UpdateSupplier(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/admin/suppliers/1", nil)
	h.UpdateSupplier(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSupplierHandler_DeleteSupplier(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/admin/suppliers/1", nil)
	h.DeleteSupplier(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSupplierHandler_GetDataQualityScore(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/suppliers/1/quality-score", nil)
	h.GetSupplierDataQualityScore(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSupplierHandler_CreateTemplate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/suppliers/templates", nil)
	h.CreateTemplate(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSupplierHandler_ListTemplates(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/suppliers/templates", nil)
	h.ListTemplates(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSupplierHandler_SetDefaultTemplate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/suppliers/templates/1/default", nil)
	h.SetDefaultTemplate(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSupplierHandler_CreateDataRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/suppliers/data-requests", nil)
	h.CreateDataRequest(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSupplierHandler_ListDataRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/suppliers/data-requests", nil)
	h.ListDataRequests(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSupplierHandler_GetDataRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/suppliers/data-requests/1", nil)
	h.GetDataRequest(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSupplierHandler_ExpireOldDataRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/suppliers/data-requests/expire-old", nil)
	h.ExpireOldDataRequests(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSupplierHandler_SubmitData(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/suppliers/data", nil)
	h.SubmitData(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSupplierHandler_ListSubmissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/suppliers/submissions", nil)
	h.ListSubmissions(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSupplierHandler_GetSubmission(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/suppliers/submissions/1", nil)
	h.GetSubmission(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSupplierHandler_ValidateSubmission(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/suppliers/submissions/1/validate", nil)
	h.ValidateSubmission(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSupplierHandler_RejectSubmission(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/suppliers/submissions/1/reject", nil)
	h.RejectSubmission(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSupplierHandler_CreateValidationRule(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/suppliers/validation-rules", nil)
	h.CreateValidationRule(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSupplierHandler_ListValidationRules(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/suppliers/validation-rules", nil)
	h.ListValidationRules(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSupplierHandler_GetSubmissionStats(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSupplierHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/suppliers/submissions/stats", nil)
	h.GetSubmissionStats(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

// ---- ERPHandler tests ----

func TestERPHandler_CreateConfig(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/erp/configs", nil)
	h.CreateConfig(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestERPHandler_ListConfigs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/erp/configs", nil)
	h.ListConfigs(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestERPHandler_GetConfig(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/erp/configs/1", nil)
	h.GetConfig(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestERPHandler_UpdateConfig(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/admin/erp/configs/1", nil)
	h.UpdateConfig(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestERPHandler_DeleteConfig(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/admin/erp/configs/1", nil)
	h.DeleteConfig(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestERPHandler_TestConnection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/erp/configs/1/test", nil)
	h.TestConnection(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestERPHandler_SyncSuppliers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/erp/sync/suppliers", nil)
	h.SyncSuppliers(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestERPHandler_SyncBOMs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/erp/sync/boms", nil)
	h.SyncBOMs(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestERPHandler_SyncCertifications(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/erp/sync/certifications", nil)
	h.SyncCertifications(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestERPHandler_ListSyncResults(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/erp/sync/results", nil)
	h.ListSyncResults(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestERPHandler_GetSyncResult(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/erp/sync/results/1", nil)
	h.GetSyncResult(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestERPHandler_GetSyncHistory(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/erp/sync/history", nil)
	h.GetSyncHistory(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestERPHandler_FetchSuppliersFromERP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/erp/suppliers", nil)
	h.FetchSuppliersFromERP(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestERPHandler_FetchBOMsFromERP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewERPHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/erp/boms", nil)
	h.FetchBOMsFromERP(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

// ---- BOMHandler tests ----

func TestBOMHandler_ParseCSV(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBOMHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/bom/parse-csv", nil)
	h.ParseCSV(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestBOMHandler_ParseJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBOMHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/bom/parse-json", nil)
	h.ParseJSON(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestBOMHandler_ValidateAndSaveBOM(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBOMHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/bom/validate", nil)
	h.ValidateAndSaveBOM(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestBOMHandler_ValidateBOMItems(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBOMHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/bom/validate-items", nil)
	h.ValidateBOMItems(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestBOMHandler_ListBOMs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBOMHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/boms", nil)
	h.ListBOMs(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestBOMHandler_GetBOM(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBOMHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/boms/1", nil)
	h.GetBOM(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestBOMHandler_DeleteBOM(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBOMHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/admin/boms/1", nil)
	h.DeleteBOM(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestBOMHandler_ComputeComposition(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBOMHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/boms/1/composition", nil)
	h.ComputeComposition(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestBOMHandler_ListCompositions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewBOMHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/boms/compositions", nil)
	h.ListCompositions(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

// ---- TreeProjectHandler tests ----

func TestTreeProjectHandler_ListProjects(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewTreeProjectHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/trees/projects", nil)
	h.ListProjects(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestTreeProjectHandler_GetProject(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewTreeProjectHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/trees/projects/1", nil)
	h.GetProject(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestTreeProjectHandler_PlantTree(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewTreeProjectHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/trees/plant", nil)
	h.PlantTree(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestTreeProjectHandler_GetUserPlantings(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewTreeProjectHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/trees/user-plantings", nil)
	h.GetUserPlantings(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestTreeProjectHandler_GetUserImpactStats(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewTreeProjectHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/trees/user-impact-stats", nil)
	h.GetUserImpactStats(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestTreeProjectHandler_RecordCreditTransaction(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewTreeProjectHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/trees/credit-transaction", nil)
	h.RecordCreditTransaction(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestTreeProjectHandler_GetUserCreditTransactions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewTreeProjectHandler(nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/trees/user-credit-transactions", nil)
	h.GetUserCreditTransactions(c)
	assert.Equal(t, http.StatusOK, w.Code)
}
