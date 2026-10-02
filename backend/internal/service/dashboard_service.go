package service

import (
	"sort"
	"time"

	"github.com/plastic-chain/backend/internal/repository"
)

// RecoveryPointStat is a compact view of a recovery point used by the ranking board.
type RecoveryPointStat struct {
	ID      uint64  `json:"id"`
	Name    string  `json:"name"`
	StockKg float64 `json:"stock_kg"`
}

// DashboardSnapshot is the stable JSON payload broadcast to connected dashboard clients.
// It carries a fixed `type` discriminator and a `ts` timestamp (milliseconds) so that
// the frontend can append it to a ring buffer without re-parsing the schema.
type DashboardSnapshot struct {
	Type             string              `json:"type"`
	Ts               int64               `json:"ts"`
	TotalRecycledKg  float64             `json:"total_recycled_kg"`
	TotalCarbonKg    float64             `json:"total_carbon_kg"`
	ActivePoints     int64               `json:"active_points"`
	TodayOrders      int64               `json:"today_orders"`
	TotalUsers       int64               `json:"total_users"`
	PointsCirculated int                 `json:"points_circulated"`
	RecoveryPoints   []RecoveryPointStat `json:"recovery_points"`
}

// DashboardService aggregates platform-wide metrics for the realtime dashboard.
type DashboardService struct {
	orderRepo    *repository.RecyclingOrderRepository
	recoveryRepo *repository.RecoveryPointRepository
	userRepo     *repository.UserRepository
	pointsRepo   *repository.PointsTransactionRepository
}

// NewDashboardService wires the repositories needed to build dashboard snapshots.
func NewDashboardService(
	orderRepo *repository.RecyclingOrderRepository,
	recoveryRepo *repository.RecoveryPointRepository,
	userRepo *repository.UserRepository,
	pointsRepo *repository.PointsTransactionRepository,
) *DashboardService {
	return &DashboardService{
		orderRepo:    orderRepo,
		recoveryRepo: recoveryRepo,
		userRepo:     userRepo,
		pointsRepo:   pointsRepo,
	}
}

// BuildSnapshot queries the repositories and assembles the current dashboard state.
// A failure in any single aggregation short-circuits and returns the error; the hub
// is responsible for skipping a failed tick rather than broadcasting a partial frame.
func (s *DashboardService) BuildSnapshot() (*DashboardSnapshot, error) {
	weightKg, carbonKg, err := s.orderRepo.SumVerified()
	if err != nil {
		return nil, err
	}

	activePoints, err := s.recoveryRepo.CountActive()
	if err != nil {
		return nil, err
	}

	todayOrders, err := s.orderRepo.CountToday()
	if err != nil {
		return nil, err
	}

	totalUsers, err := s.userRepo.CountAll()
	if err != nil {
		return nil, err
	}

	pointsCirculated, err := s.pointsRepo.SumAbsAmount()
	if err != nil {
		return nil, err
	}

	points, err := s.recoveryRepo.ListActive()
	if err != nil {
		return nil, err
	}
	ranked := make([]RecoveryPointStat, 0, len(points))
	for _, p := range points {
		ranked = append(ranked, RecoveryPointStat{ID: p.ID, Name: p.Name, StockKg: p.CurrentStockKg})
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].StockKg == ranked[j].StockKg {
			return ranked[i].ID < ranked[j].ID
		}
		return ranked[i].StockKg > ranked[j].StockKg
	})

	return &DashboardSnapshot{
		Type:             "snapshot",
		Ts:               time.Now().UnixMilli(),
		TotalRecycledKg:  weightKg,
		TotalCarbonKg:    carbonKg,
		ActivePoints:     activePoints,
		TodayOrders:      todayOrders,
		TotalUsers:       totalUsers,
		PointsCirculated: pointsCirculated,
		RecoveryPoints:   ranked,
	}, nil
}
