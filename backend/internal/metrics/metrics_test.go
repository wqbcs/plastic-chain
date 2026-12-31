package metrics

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/jwt"
)

func initTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&model.RecyclingOrder{},
		&model.BatchPassport{},
		&model.ExchangeOrder{},
		&model.RecoveryPoint{},
		&model.Notification{},
		&model.User{},
	))
	return db
}

func TestHTTPMiddlewareCapturesRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(HTTPMiddleware())
	r.GET("/test", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	r.POST("/write", func(c *gin.Context) { c.String(http.StatusCreated, "created") })
	r.GET("/err", func(c *gin.Context) { c.String(http.StatusBadRequest, "bad") })

	// Hit each route.
	for i := 0; i < 3; i++ {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/test", nil))
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("POST", "/write", nil))
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/err", nil))

	// Scrape the default registry.
	body := registryBody(t)
	require.Contains(t, body, `plastic_chain_http_requests_total{method="GET",path="/test",status_class="2xx"`)
	require.Contains(t, body, `plastic_chain_http_requests_total{method="POST",path="/write",status_class="2xx"`)
	require.Contains(t, body, `plastic_chain_http_requests_total{method="GET",path="/err",status_class="4xx"`)
}

func TestHTTPMiddlewareInFlight(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(HTTPMiddleware())
	r.GET("/slow", func(c *gin.Context) {
		// Check in-flight during the request.
		w := httptest.NewRecorder()
		sreq := httptest.NewRequest("GET", "/metrics", nil)
		promhttp.Handler().ServeHTTP(w, sreq)
		body := w.Body.String()
		require.Contains(t, body, `plastic_chain_http_requests_in_flight{method="GET"}`)
		c.String(http.StatusOK, "done")
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/slow", nil))
	require.Equal(t, http.StatusOK, w.Code)
}

func TestBusinessMetricsCollect(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := initTestDB(t)

	recyclingRepo := repository.NewRecyclingOrderRepository(db)
	batchRepo := repository.NewBatchPassportRepository(db)
	exchangeRepo := repository.NewExchangeOrderRepository(db)
	recoveryRepo := repository.NewRecoveryPointRepository(db)
	notifRepo := repository.NewNotificationRepository(db)
	userRepo := repository.NewUserRepository(db)

	// Seed data.
	db.Create(&model.User{OpenID: "o1", Nickname: "U1", InviteCode: "INV1"})
	db.Create(&model.User{OpenID: "o2", Nickname: "U2", InviteCode: "INV2"})
	db.Create(&model.BatchPassport{BatchNo: "B1", Status: model.PassportPending})
	db.Create(&model.BatchPassport{BatchNo: "B2", Status: model.PassportDone, RegistryID: "reg-1"})
	db.Create(&model.BatchPassport{BatchNo: "B3", Status: model.PassportShipped})
	db.Create(&model.Notification{Title: "n1", IsRead: false})
	db.Create(&model.Notification{Title: "n2", IsRead: true})

	biz := NewBusinessMetrics(recyclingRepo, exchangeRepo, batchRepo, recoveryRepo, notifRepo, userRepo)
	biz.Collect()

	body := registryBody(t)
	require.Contains(t, body, "plastic_chain_users_total 2")
	require.Contains(t, body, "plastic_chain_dpp_passports_pending 1")
	require.Contains(t, body, "plastic_chain_dpp_passports_done 1")
	require.Contains(t, body, "plastic_chain_dpp_passports_shipped 1")
	require.Contains(t, body, "plastic_chain_dpp_passports_registered 1")
	require.Contains(t, body, "plastic_chain_notifications_total 2")
	require.Contains(t, body, "plastic_chain_notifications_read 1")
}

func TestBusinessMetricsNilRepo(t *testing.T) {
	gin.SetMode(gin.TestMode)
	biz := NewBusinessMetrics(nil, nil, nil, nil, nil, nil)
	// Should not panic.
	biz.Collect()
	// Registry still has the gauges (at zero).
	body := registryBody(t)
	require.Contains(t, body, "plastic_chain_users_total")
}

func TestGoGoroutinesGauge(t *testing.T) {
	body := registryBody(t)
	require.Contains(t, body, "plastic_chain_go_goroutines")
	require.Contains(t, body, "# HELP plastic_chain_go_goroutines")
}

func TestHTTPMiddlewarePathUnknown(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(HTTPMiddleware())
	// Handle unmatched routes via NoRoute.
	r.NoRoute(func(c *gin.Context) { c.String(http.StatusNotFound, "not found") })

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/no/such/route", nil))
	require.Equal(t, http.StatusNotFound, w.Code)

	// c.FullPath() is empty for NoRoute handlers, so HTTPMiddleware falls back
	// to "/unknown". That is the intended design: unknown routes still get
	// recorded with a stable bucket label.
	body := registryBody(t)
	require.Contains(t, body, `path="/unknown"`)
	require.Contains(t, body, `status_class="4xx"`)
}

// setupMetricsEngine mirrors app.registerObservability: registers /metrics
// with Collect called before delegating to promhttp, then returns the engine
// for caller to add routes and test the endpoint.
func setupMetricsEngine(t *testing.T, biz *BusinessMetrics) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(HTTPMiddleware())
	r.GET("/metrics", func(c *gin.Context) {
		biz.Collect()
		promhttp.Handler().ServeHTTP(c.Writer, c.Request)
	})
	r.GET("/health", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	return r
}

func TestMetricsEndpoint(t *testing.T) {
	db := initTestDB(t)
	userRepo := repository.NewUserRepository(db)
	db.Create(&model.User{OpenID: "o1", Nickname: "U1", InviteCode: "INV1"})

	biz := NewBusinessMetrics(nil, nil, nil, nil, nil, userRepo)
	r := setupMetricsEngine(t, biz)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	require.Equal(t, http.StatusOK, w.Code)
	body := w.Body.String()
	require.Contains(t, body, "plastic_chain_users_total 1")
	require.Contains(t, body, "plastic_chain_http_requests_total")
	require.Contains(t, body, "plastic_chain_http_request_duration_seconds")
}

func TestMetricsCollectOnEachScrape(t *testing.T) {
	db := initTestDB(t)
	userRepo := repository.NewUserRepository(db)
	db.Create(&model.User{OpenID: "o1", Nickname: "U1", InviteCode: "INV1"})
	db.Create(&model.User{OpenID: "o2", Nickname: "U2", InviteCode: "INV2"})

	biz := NewBusinessMetrics(nil, nil, nil, nil, nil, userRepo)
	r := setupMetricsEngine(t, biz)

	// First scrape: 2 users.
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	body := w.Body.String()
	require.Contains(t, body, "plastic_chain_users_total 2")

	// Insert another user directly into DB, scrape again.
	db.Create(&model.User{OpenID: "o3", Nickname: "U3", InviteCode: "INV3"})
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	body = w.Body.String()
	require.Contains(t, body, "plastic_chain_users_total 3")
}

func TestStatusClassBounds(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.Equal(t, "1xx", statusClassOf(100))
	require.Equal(t, "2xx", statusClassOf(200))
	require.Equal(t, "2xx", statusClassOf(299))
	require.Equal(t, "3xx", statusClassOf(300))
	require.Equal(t, "3xx", statusClassOf(399))
	require.Equal(t, "4xx", statusClassOf(400))
	require.Equal(t, "4xx", statusClassOf(499))
	require.Equal(t, "5xx", statusClassOf(500))
	require.Equal(t, "5xx", statusClassOf(599))
}

func registryBody(t *testing.T) string {
	t.Helper()
	w := httptest.NewRecorder()
	promhttp.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	require.Equal(t, http.StatusOK, w.Code)
	return w.Body.String()
}

func TestMain(m *testing.M) {
	os.Setenv("JWT_SECRET", "test-secret-key-for-jwt-signing-at-least-32-chars!!")
	if err := jwt.Init(os.Getenv("JWT_SECRET")); err != nil {
		panic("jwt.Init failed: " + err.Error())
	}
	m.Run()
}

// TestNorthStarMonthlyGauge 把「月度循环塑料总重量」这条 gauge 的语义钉死：
// 它必须是本月已核验重量，而不是累计量；未核验的订单不能把它抬上去。
// 这个数会出现在监控告警和对外口径里，写错一次就没人再信第二次。
func TestNorthStarMonthlyGauge(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := initTestDB(t)
	orderRepo := repository.NewRecyclingOrderRepository(db)

	// 本月已核验 6.5kg
	counted := model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 6.5}
	require.NoError(t, orderRepo.Create(&counted))
	require.NoError(t, orderRepo.UpdateStatus(counted.ID, "VERIFIED", nil))

	// 本月未核验 99kg：不能计入
	skipped := model.RecyclingOrder{UserId: 2, MaterialType: "HDPE", WeightKg: 99}
	require.NoError(t, orderRepo.Create(&skipped))

	// 上月已核验 30kg：进累计、不进本月。
	// 不能用 time.Now().AddDate(0,-1,0)：月末（如 12/31）退一个月会落到不存在的
	// 11/31，被 Go 归一化成 12/1，反而落进本月窗口。这里直接取上个月月中某天，
	// 每个自然月都存在，规避 AddDate 跨月归一化滚动（与 period.TrailingMonths 同思路）。
	backdated := model.RecyclingOrder{UserId: 3, MaterialType: "PP", WeightKg: 30}
	require.NoError(t, orderRepo.Create(&backdated))
	lastMonthAt := func() time.Time {
		now := time.Now()
		return time.Date(now.Year(), now.Month()-1, 15, 12, 0, 0, 0, now.Location())
	}()
	require.NoError(t, db.Model(&model.RecyclingOrder{}).Where("id = ?", backdated.ID).
		Update("created_at", lastMonthAt).Error)
	require.NoError(t, orderRepo.UpdateStatus(backdated.ID, "VERIFIED", nil))

	biz := NewBusinessMetrics(orderRepo, nil, nil, nil, nil, nil)
	biz.Collect()

	body := registryBody(t)
	require.Contains(t, body, "plastic_chain_north_star_monthly_kg 6.5")
	require.NotContains(t, body, "plastic_chain_north_star_monthly_kg 105.5")
}

// TestNorthStarMonthlyGaugeNilRepo guards the scrape path when the order repo
// is unavailable: the gauge must stay at its previous value (0 by default)
// instead of panicking and killing the whole /metrics scrape.
func TestNorthStarMonthlyGaugeNilRepo(t *testing.T) {
	gin.SetMode(gin.TestMode)
	biz := NewBusinessMetrics(nil, nil, nil, nil, nil, nil)
	biz.Collect()
	body := registryBody(t)
	require.Contains(t, body, "plastic_chain_north_star_monthly_kg")
}
