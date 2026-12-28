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
//
// # 为什么 lat/lng 是可选的
//
// 原实现把 lat/lng 定为必填，前端拿不到定位时只能传 (0,0) 兜底。那一刻
// haversine 是从几内亚湾（0°N,0°E）起算的：兰州到那里的直线距离约 1.1 万公里，
// 于是「最近的点位」变成了排序里随便哪一个，页面还一本正经显示 11126.3 km。
// 距离是这个页面唯一的信息量，编一个出来比留空更糟。
//
// 现在的契约：
//   - 同时给 lat 与 lng → 照旧返回带 distance_m 的距离序；
//   - 同时不给 → 返回真实点位列，distance_m 全为 null，origin 为 null；
//   - 只给一个 → 400（客户端 bug，不猜）。
func (h *MapHandler) GetNearby(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if limit <= 0 {
		limit = 20
	}

	rawLat, rawLng := c.Query("lat"), c.Query("lng")
	if (rawLat == "") != (rawLng == "") {
		response.BadRequest(c, "lat and lng must be provided together")
		return
	}

	if rawLat == "" {
		points, err := h.locationSvc.ListActive(limit)
		if err != nil {
			response.InternalError(c, "failed to load recovery points")
			return
		}
		response.Success(c, gin.H{
			"origin": nil,
			"points": publicPointsWithDist(points),
			"count":  len(points),
		})
		return
	}

	lat, err1 := strconv.ParseFloat(rawLat, 64)
	lng, err2 := strconv.ParseFloat(rawLng, 64)
	if err1 != nil || err2 != nil {
		response.BadRequest(c, "lat and lng are required numbers")
		return
	}

	points, err := h.locationSvc.Nearest(lat, lng, limit)
	if err != nil {
		response.InternalError(c, "failed to load nearby points")
		return
	}
	response.Success(c, gin.H{
		"origin": gin.H{"lat": lat, "lng": lng},
		"points": publicPointsWithDist(points),
		"count":  len(points),
	})
}
