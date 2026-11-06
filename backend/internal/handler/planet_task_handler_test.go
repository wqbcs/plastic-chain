package handler

// Planet/Task 游戏化端点测试（真实无依赖服务 + carbonOf 注入）。
// 由原 stub_handlers_test.go 按域拆分而来（纯机械移动，零行为变化）。
import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/service/gamification"
	"github.com/stretchr/testify/assert"
)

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
	// 进度未落库前必须显式 501，不能用恒零冒充真实进度。
	assertNotImplemented501(t, w, "TaskHandler.GetTaskProgress")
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
	// 写接口未落库时不得返回 2xx，否则调用方会以为进度已被记住。
	assertNotImplemented501(t, w, "TaskHandler.UpdateTaskProgress")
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
	// 发奖未与积分流水同事务落地前，禁止返回"领取成功"。
	assertNotImplemented501(t, w, "TaskHandler.ClaimReward")
}
