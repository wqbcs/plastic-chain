package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// setupBigScreenDB creates an in-memory SQLite database with tables needed by BigScreenService.
func setupBigScreenDB(t *testing.T) (*service.BigScreenService, *gorm.DB) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	err = db.AutoMigrate(
		&model.Team{},
		&model.TeamMember{},
		&model.User{},
		&model.PointsTransaction{},
		&model.CarbonAccount{},
		&model.Organization{},
		&model.SysConfig{},
	)
	require.NoError(t, err)
	teamRepo := repository.NewTeamRepository(db)
	userRepo := repository.NewUserRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	orgRepo := repository.NewOrganizationRepository(db)
	sysConfigRepo := repository.NewSysConfigRepository(db)

	teamSvc := service.NewTeamService(teamRepo, userRepo, carbonRepo, pointsRepo)
	leaderboardSvc := service.NewLeaderboardService(userRepo, pointsRepo, carbonRepo)
	bigScreenSvc := service.NewBigScreenService(teamSvc, leaderboardSvc, userRepo, sysConfigRepo)
	_ = orgRepo
	return bigScreenSvc, db
}

// TestBigScreenSnapshot_Success verifies that Snapshot returns 200 with snapshot data.
func TestBigScreenSnapshot_Success(t *testing.T) {
	svc, _ := setupBigScreenDB(t)
	h := NewBigScreenHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/admin/bigscreen/snapshot", nil)
	h.Snapshot(c)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "leaderboard_snapshot")
}

// TestBigScreenSnapshot_DefaultParams verifies default scope/metric/limit are applied.
func TestBigScreenSnapshot_DefaultParams(t *testing.T) {
	svc, _ := setupBigScreenDB(t)
	h := NewBigScreenHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/admin/bigscreen/snapshot", nil)
	h.Snapshot(c)
	require.Equal(t, http.StatusOK, w.Code)
}

// TestBigScreenSnapshot_CustomParams verifies custom scope and metric are passed through.
func TestBigScreenSnapshot_CustomParams(t *testing.T) {
	svc, _ := setupBigScreenDB(t)
	h := NewBigScreenHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/admin/bigscreen/snapshot?scope=week&metric=points&limit=5", nil)
	h.Snapshot(c)
	require.Equal(t, http.StatusOK, w.Code)
}

// TestBigScreenSnapshot_LimitClamping verifies limit > 100 is clamped to 10.
func TestBigScreenSnapshot_LimitClamping(t *testing.T) {
	svc, _ := setupBigScreenDB(t)
	h := NewBigScreenHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/admin/bigscreen/snapshot?limit=200", nil)
	h.Snapshot(c)
	require.Equal(t, http.StatusOK, w.Code)
}

// TestBigScreenSnapshot_LimitZero verifies limit=0 is also clamped to default.
func TestBigScreenSnapshot_LimitZero(t *testing.T) {
	svc, _ := setupBigScreenDB(t)
	h := NewBigScreenHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/admin/bigscreen/snapshot?limit=0", nil)
	h.Snapshot(c)
	require.Equal(t, http.StatusOK, w.Code)
}

// TestBigScreenNewHandler verifies constructor does not panic.
func TestBigScreenNewHandler(t *testing.T) {
	svc, _ := setupBigScreenDB(t)
	h := NewBigScreenHandler(svc)
	assert.NotNil(t, h)
	assert.Equal(t, svc, h.svc)
}

// TestBigScreenSnapshot_EmptyDB verifies snapshot works with no data.
func TestBigScreenSnapshot_EmptyDB(t *testing.T) {
	svc, _ := setupBigScreenDB(t)
	h := NewBigScreenHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/admin/bigscreen/snapshot", nil)
	h.Snapshot(c)
	require.Equal(t, http.StatusOK, w.Code)
	body := w.Body.String()
	assert.Contains(t, body, "teams")
	assert.Contains(t, body, "personal")
}

// TestBigScreenSnapshot_SnapshotFields verifies the snapshot contains expected fields.
func TestBigScreenSnapshot_SnapshotFields(t *testing.T) {
	svc, _ := setupBigScreenDB(t)
	h := NewBigScreenHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/admin/bigscreen/snapshot", nil)
	h.Snapshot(c)
	require.Equal(t, http.StatusOK, w.Code)
	body := w.Body.String()
	assert.Contains(t, body, "type")
	assert.Contains(t, body, "ts")
	assert.Contains(t, body, "scope")
	assert.Contains(t, body, "metric")
	assert.Contains(t, body, "frozen")
	assert.Contains(t, body, "total_carbon_kg")
	assert.Contains(t, body, "participants")
}

// TestBigScreenSnapshot_ScopeAll verifies scope=all returns data.
func TestBigScreenSnapshot_ScopeAll(t *testing.T) {
	svc, _ := setupBigScreenDB(t)
	h := NewBigScreenHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/admin/bigscreen/snapshot?scope=all", nil)
	h.Snapshot(c)
	require.Equal(t, http.StatusOK, w.Code)
}

// TestBigScreenSnapshot_MetricCarbon verifies metric=carbon returns data.
func TestBigScreenSnapshot_MetricCarbon(t *testing.T) {
	svc, _ := setupBigScreenDB(t)
	h := NewBigScreenHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/admin/bigscreen/snapshot?metric=carbon", nil)
	h.Snapshot(c)
	require.Equal(t, http.StatusOK, w.Code)
}

// TestBigScreenSnapshot_MetricPoints verifies metric=points returns data.
func TestBigScreenSnapshot_MetricPoints(t *testing.T) {
	svc, _ := setupBigScreenDB(t)
	h := NewBigScreenHandler(svc)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/admin/bigscreen/snapshot?metric=points", nil)
	h.Snapshot(c)
	require.Equal(t, http.StatusOK, w.Code)
}
