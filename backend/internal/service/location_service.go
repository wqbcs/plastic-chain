package service

import (
	"math"
	"sort"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
)

// ===== CO-1 / UX-2 就近回收点（Go 端 haversine，保证 DB 可移植） =====
//
// 距离计算严格在应用层（Go）完成，绝不写 SQL 距离/几何函数，从而同时兼容
// MySQL 与测试用的纯 Go SQLite 驱动（docs/R12-second-wave-ARCHITECTURE.md Q2）。

// RecoveryPointWithDist is a recovery point decorated with its haversine
// distance (meters) from the caller's location.
type RecoveryPointWithDist struct {
	model.RecoveryPoint
	DistanceM float64 `json:"distance_m"`
}

// LocationService computes nearby active recovery points and their distances.
type LocationService interface {
	HaversineKm(aLat, aLng, bLat, bLng float64) float64
	Nearest(lat, lng float64, limit int) ([]RecoveryPointWithDist, error)
}

type locationService struct {
	recoveryRepo *repository.RecoveryPointRepository
}

// NewLocationService builds a LocationService.
func NewLocationService(recoveryRepo *repository.RecoveryPointRepository) LocationService {
	return &locationService{recoveryRepo: recoveryRepo}
}

const earthRadiusKm = 6371.0

// HaversineKm returns the great-circle distance (km) between two coordinates.
func (s *locationService) HaversineKm(aLat, aLng, bLat, bLng float64) float64 {
	dLat := (bLat - aLat) * math.Pi / 180.0
	dLng := (bLng - aLng) * math.Pi / 180.0
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(aLat*math.Pi/180.0)*math.Cos(bLat*math.Pi/180.0)*math.Sin(dLng/2)*math.Sin(dLng/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadiusKm * c
}

// Nearest returns up to limit active recovery points ordered by ascending
// haversine distance from (lat, lng). Distance is computed in Go (DB-portable).
func (s *locationService) Nearest(lat, lng float64, limit int) ([]RecoveryPointWithDist, error) {
	points, err := s.recoveryRepo.ListActive()
	if err != nil {
		return nil, err
	}
	out := make([]RecoveryPointWithDist, 0, len(points))
	for _, p := range points {
		out = append(out, RecoveryPointWithDist{
			RecoveryPoint: p,
			DistanceM:     s.HaversineKm(lat, lng, p.Lat, p.Lng) * 1000.0,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].DistanceM < out[j].DistanceM
	})
	if limit > 0 && limit < len(out) {
		out = out[:limit]
	}
	return out, nil
}
