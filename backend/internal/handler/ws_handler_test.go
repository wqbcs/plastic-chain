package handler_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/app"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupDashboardWSApp(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&model.User{},
		&model.CarbonAccount{},
		&model.PointsTransaction{},
	))

	// Seed user
	err = db.Create(&model.User{
		OpenID:        "testuser",
		Nickname:      "Test User",
		PointsBalance: 500,
	}).Error
	require.NoError(t, err)

	// Seed carbon account
	err = db.Create(&model.CarbonAccount{
		UserID:                 1,
		TotalCarbonReductionKg: 100.5,
		BadgeLevel:             "SILVER",
	}).Error
	require.NoError(t, err)

	r := app.BuildApp(db)
	return r
}

func TestDashboardWSHandler_RouteExists(t *testing.T) {
	r := setupDashboardWSApp(t)
	require.NotNil(t, r)

	// Verify the route exists by checking handler registration
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/ws/dashboard", nil)
	r.ServeHTTP(w, req)

	// Without proper websocket upgrade, we expect a 400 or connection close
	require.NotEqual(t, http.StatusNotFound, w.Code, "route should exist")
}

func TestDashboardWSHandler_WithToken(t *testing.T) {
	r := setupDashboardWSApp(t)

	// Test with token query parameter
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/ws/dashboard?token=invalid", nil)
	r.ServeHTTP(w, req)

	// Should not return 404
	require.NotEqual(t, http.StatusNotFound, w.Code)
}

func TestDashboardWSHandler_NoToken(t *testing.T) {
	r := setupDashboardWSApp(t)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/ws/dashboard", nil)
	r.ServeHTTP(w, req)

	require.NotEqual(t, http.StatusNotFound, w.Code)
}

func TestNotifyWSHandler_RouteExists(t *testing.T) {
	r := setupDashboardWSApp(t)
	require.NotNil(t, r)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/ws/notify", nil)
	r.ServeHTTP(w, req)

	require.NotEqual(t, http.StatusNotFound, w.Code)
}

func TestNotifyWSHandler_WithToken(t *testing.T) {
	r := setupDashboardWSApp(t)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/ws/notify?token=invalid", nil)
	r.ServeHTTP(w, req)

	require.NotEqual(t, http.StatusNotFound, w.Code)
}

func TestLeaderboardWSHandler_RouteExists(t *testing.T) {
	r := setupDashboardWSApp(t)
	require.NotNil(t, r)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/ws/leaderboard", nil)
	r.ServeHTTP(w, req)

	require.NotEqual(t, http.StatusNotFound, w.Code)
}

func TestLeaderboardWSHandler_WithParams(t *testing.T) {
	r := setupDashboardWSApp(t)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/ws/leaderboard?scope=all&metric=carbon", nil)
	r.ServeHTTP(w, req)

	require.NotEqual(t, http.StatusNotFound, w.Code)
}
