package app

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/plastic-chain/backend/internal/model"
)

// TestObservabilityMiddlewareMounted is the regression test for the audit's
// "Prometheus HTTP middleware was defined-and-tested but never mounted" finding.
// BuildApp must now call r.Use(metrics.HTTPMiddleware()) so every request is
// recorded on the default registry.
//
// We scrape the registry before and after a real request through the engine:
// the labeled http_requests_total series must appear only after the request,
// proving the middleware is in the chain (a Counter with no increments emits
// no series at all).
func TestObservabilityMiddlewareMounted(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&model.User{},
		&model.CarbonAccount{},
		&model.PointsTransaction{},
		&model.RecyclingOrder{},
		&model.CarbonCoefficient{},
		&model.RecoveryPoint{},
		&model.SysConfig{},
		&model.RefreshToken{},
		&model.Challenge{},
	))

	r := BuildApp(db)
	require.NotNil(t, r)

	// Before any request: the metric should have no labeled series yet.
	before := scrape(t)
	require.NotContains(t, before, "plastic_chain_http_requests_total{",
		"metric should not have any samples before a request")

	// Drive a request through the real engine (response code is irrelevant —
	// the middleware records every request regardless of outcome).
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/health-or-any-unmatched-path", nil))

	// After the request: a labeled series must exist, proving the middleware ran.
	after := scrape(t)
	require.Contains(t, after, "plastic_chain_http_requests_total{",
		"HTTP request counter missing from registry — metrics.HTTPMiddleware() is not mounted in BuildApp")
}

func scrape(t *testing.T) string {
	t.Helper()
	w := httptest.NewRecorder()
	promhttp.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	require.Equal(t, http.StatusOK, w.Code)
	return w.Body.String()
}
