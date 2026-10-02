package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/stretchr/testify/assert"
)

type mockLocationService struct{}

func (m *mockLocationService) HaversineKm(aLat, aLng, bLat, bLng float64) float64 { return 0 }
func (m *mockLocationService) Nearest(lat, lng float64, limit int) ([]service.RecoveryPointWithDist, error) {
	return nil, nil
}

func TestMapHandler_GetNearby(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewMapHandler(&mockLocationService{})
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/map/nearby?lat=39.9&lng=116.4", nil)
	h.GetNearby(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestMapHandler_GetNearby_MissingParams(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewMapHandler(&mockLocationService{})
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/map/nearby", nil)
	h.GetNearby(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestMapHandler_GetNearby_InvalidLat(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewMapHandler(&mockLocationService{})
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/map/nearby?lat=abc&lng=116.4", nil)
	h.GetNearby(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}
