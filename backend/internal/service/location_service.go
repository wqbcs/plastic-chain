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
//
// DistanceM 是 *float64 而不是 float64：没有调用方坐标时必须能表达「距离未知」。
// 用 0 表示未知会在前端排到第一位——「0 米，就在脚下」是最坏的一种撒谎方式，
// 用户按它走过去只会白跑一趟。指针让 JSON 里如实出现 null。
type RecoveryPointWithDist struct {
	model.RecoveryPoint
	DistanceM *float64 `json:"distance_m"`
}

// LocationService computes nearby active recovery points and their distances.
type LocationService interface {
	HaversineKm(aLat, aLng, bLat, bLng float64) float64
	Nearest(lat, lng float64, limit int) ([]RecoveryPointWithDist, error)
	// ListActive 返回无坐标场景下的点位列表（distance_m 为 null）。
	// 定位被拒/浏览器不支持地理定位时，前端仍要能列出真实点位，
	// 但不能编造距离——所以这条路径存在。
	ListActive(limit int) ([]RecoveryPointWithDist, error)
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
		d := s.HaversineKm(lat, lng, p.Lat, p.Lng) * 1000.0
		out = append(out, RecoveryPointWithDist{
			RecoveryPoint: p,
			DistanceM:     &d,
		})
	}
	// 每个元素各自持有独立的 d，循环变量 d 在 Go 1.22+ 每轮独立；这里仍
	// 显式在循环体内取地址，避免低版本语义下全部指向同一个变量。
	sort.SliceStable(out, func(i, j int) bool {
		return *out[i].DistanceM < *out[j].DistanceM
	})
	if limit > 0 && limit < len(out) {
		out = out[:limit]
	}
	return out, nil
}

// ListActive returns up to limit active recovery points without distances.
//
// 排序刻意用「名称 ASC」而不是任何与位置有关的量：既然不知道调用方在哪，
// 就没有任何一个顺序比字母序更「近」。前端会按可用状态分组展示。
func (s *locationService) ListActive(limit int) ([]RecoveryPointWithDist, error) {
	points, err := s.recoveryRepo.ListActive()
	if err != nil {
		return nil, err
	}
	out := make([]RecoveryPointWithDist, 0, len(points))
	for _, p := range points {
		out = append(out, RecoveryPointWithDist{RecoveryPoint: p})
	}
	if limit > 0 && limit < len(out) {
		out = out[:limit]
	}
	return out, nil
}
