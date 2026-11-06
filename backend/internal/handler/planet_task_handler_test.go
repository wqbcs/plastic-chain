package handler

// Planet/Task 游戏化端点测试。
// Planet 域为真实 PlanetService + carbonOf 注入；Task 域为真实 service 实现
// + sqlite（覆盖进度派生与领取事务的完整链路）。
import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/internal/service/gamification"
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

// newTaskHandler builds the real task center over an in-memory sqlite DB.
func newTaskHandler(t *testing.T) (*TaskHandler, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(
		&model.User{}, &model.CarbonAccount{}, &model.RecyclingOrder{},
		&model.InviteRelation{}, &model.PointsTransaction{}, &model.TaskClaim{},
		&model.TaskShare{},
	))
	svc := service.NewTaskService(
		gamification.NewTaskCatalog(),
		repository.NewRecyclingOrderRepository(db),
		repository.NewInviteRelationRepository(db),
		repository.NewCarbonRepository(db),
		repository.NewPointsTransactionRepository(db),
		repository.NewTaskClaimRepository(db),
		repository.NewTaskShareRepository(db),
		gamification.NewPlanetService(),
	)
	return NewTaskHandler(svc), db
}

func TestTaskHandler_ListActive(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, _ := newTaskHandler(t)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/gamification/tasks", nil)
	h.ListActive(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "tasks")
}

func TestTaskHandler_GetDailyTasks(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, _ := newTaskHandler(t)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/gamification/tasks/daily", nil)
	h.GetDailyTasks(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "DAILY")
}

func TestTaskHandler_GetWeeklyTasks(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, _ := newTaskHandler(t)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/gamification/tasks/weekly", nil)
	h.GetWeeklyTasks(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "WEEKLY")
}

func TestTaskHandler_ListProgress(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, db := newTaskHandler(t)
	require.NoError(t, db.Create(&model.User{OpenID: "handler-open-1", PointsBalance: 0}).Error)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("user_id", uint64(1))
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/gamification/tasks/progress", nil)
	h.ListProgress(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "metric_supported")
	assert.Contains(t, w.Body.String(), "period_key")
}

func TestTaskHandler_GetTaskProgress_UnknownTask(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, db := newTaskHandler(t)
	require.NoError(t, db.Create(&model.User{OpenID: "handler-open-2"}).Error)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("user_id", uint64(1))
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/gamification/tasks/999/progress", nil)
	c.Params = []gin.Param{{Key: "id", Value: "999"}}
	h.GetTaskProgress(c)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestTaskHandler_GetTaskProgress_RealZero(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, db := newTaskHandler(t)
	require.NoError(t, db.Create(&model.User{OpenID: "handler-open-3"}).Error)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("user_id", uint64(1))
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/gamification/tasks/1/progress", nil)
	c.Params = []gin.Param{{Key: "id", Value: "1"}}
	h.GetTaskProgress(c)
	// 没有核销记录 → 真实进度 0（这是事实，不是占位符）。
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"current":0`)
}

func TestTaskHandler_UpdateTaskProgress_Gone(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, _ := newTaskHandler(t)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("user_id", uint64(1))
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/gamification/tasks/1/progress",
		strings.NewReader(`{"increment":2}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = []gin.Param{{Key: "id", Value: "1"}}
	h.UpdateTaskProgress(c)
	// 客户端自行上报进度 = 刷分洞；该能力已被产品性移除，410 而非 501。
	assert.Equal(t, http.StatusGone, w.Code)
}

func TestTaskHandler_ClaimReward_RequiresAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, _ := newTaskHandler(t)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/gamification/tasks/1/claim", nil)
	c.Params = []gin.Param{{Key: "id", Value: "1"}}
	h.ClaimReward(c)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestTaskHandler_ClaimReward_NotCompleted(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, db := newTaskHandler(t)
	require.NoError(t, db.Create(&model.User{OpenID: "handler-open-4"}).Error)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("user_id", uint64(1))
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/gamification/tasks/1/claim", nil)
	c.Params = []gin.Param{{Key: "id", Value: "1"}}
	h.ClaimReward(c)
	assert.Equal(t, http.StatusPreconditionFailed, w.Code)
}

func TestTaskHandler_ClaimReward_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, db := newTaskHandler(t)
	require.NoError(t, db.Create(&model.User{OpenID: "handler-open-5", PointsBalance: 0}).Error)
	now := time.Now()
	require.NoError(t, db.Create(&model.RecyclingOrder{
		UserId: 1, MaterialType: "PET", WeightKg: 1, CarbonReductionKg: 1,
		VerifyCode: "handler-vc", VerifyCodeExpiresAt: now.Add(time.Hour),
		Status: "VERIFIED", CreatedAt: now, UpdatedAt: now,
	}).Error)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("user_id", uint64(1))
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/gamification/tasks/1/claim", nil)
	c.Params = []gin.Param{{Key: "id", Value: "1"}}
	h.ClaimReward(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"reward_points":50`)

	// 第二次领取 → 409。
	w = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(w)
	c.Set("user_id", uint64(1))
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/gamification/tasks/1/claim", nil)
	c.Params = []gin.Param{{Key: "id", Value: "1"}}
	h.ClaimReward(c)
	assert.Equal(t, http.StatusConflict, w.Code)
}

func TestTaskHandler_RecordShare_RequiresAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, _ := newTaskHandler(t)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/gamification/tasks/share", strings.NewReader(`{"channel":"wechat"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	h.RecordShare(c)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestTaskHandler_RecordShare_InvalidChannel(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, db := newTaskHandler(t)
	require.NoError(t, db.Create(&model.User{OpenID: "handler-share-bad"}).Error)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("user_id", uint64(1))
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/gamification/tasks/share", strings.NewReader(`{"channel":"sms"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	h.RecordShare(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestTaskHandler_RecordShare_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, db := newTaskHandler(t)
	require.NoError(t, db.Create(&model.User{OpenID: "handler-share-ok"}).Error)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("user_id", uint64(1))
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/gamification/tasks/share", strings.NewReader(`{"channel":"wechat"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	h.RecordShare(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"recorded":true`)

	// 同一天再次上报：recorded=false，但不是错误。
	w = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(w)
	c.Set("user_id", uint64(1))
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/gamification/tasks/share", strings.NewReader(`{"channel":"moments"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	h.RecordShare(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"recorded":false`)
}
