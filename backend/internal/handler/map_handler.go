package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/response"
)

// MapHandler exposes the CO-1 / UX-2 nearby recovery-point endpoint.
type MapHandler struct {
	locationSvc service.LocationService
}

// NewMapHandler builds a MapHandler.
func NewMapHandler(locationSvc service.LocationService) *MapHandler {
	return &MapHandler{locationSvc: locationSvc}
}

// GetNearby returns active recovery points ordered by ascending haversine
// distance from the caller-supplied (lat, lng). Distance is computed in Go
// (DB-portable) — see docs/R12-second-wave-ARCHITECTURE.md Q2.
func (h *MapHandler) GetNearby(c *gin.Context) {
	lat, err1 := strconv.ParseFloat(c.Query("lat"), 64)
	lng, err2 := strconv.ParseFloat(c.Query("lng"), 64)
	if err1 != nil || err2 != nil {
		response.BadRequest(c, "lat and lng are required numbers")
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if limit <= 0 {
		limit = 20
	}

	points, err := h.locationSvc.Nearest(lat, lng, limit)
	if err != nil {
		response.InternalError(c, "failed to load nearby points")
		return
	}
	response.Success(c, gin.H{
		"origin":  gin.H{"lat": lat, "lng": lng},
		"points":  points,
		"count":   len(points),
	})
}
