package service

import (
	"encoding/json"
	"math"
	"sort"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/errcode"
)

// ===== R12 FE-4 智能派单 / 分布式微循环调度 =====
//
// 所有距离 / 容量 / 碳减排计算都在 Go 完成；仓储层只做 WHERE / COUNT，
// 严禁 SQL 距离 / 几何 / 聚合函数（sqlite 内存库可测硬约束）。

// defaultTopN is the default number of candidate points surfaced to the C-end.
const defaultTopN = 3

// CandidatePoint is a recovery point recommended to the C-end (Top-N snapshot).
type CandidatePoint struct {
	PointID     uint64  `json:"point_id"`
	Name        string  `json:"name"`
	DistanceM   float64 `json:"distance_m"`
	RemainingKg float64 `json:"remaining_kg"`
	Lat         float64 `json:"lat"`
	Lng         float64 `json:"lng"`
}

// PointLoad is the read-only per-point aggregate shown on the dispatch board.
type PointLoad struct {
	PointID       uint64  `json:"point_id"`
	Name          string  `json:"name"`
	LoadPct       float64 `json:"load_pct"`       // current_stock / capacity_per_day
	TodayAssigned int64   `json:"today_assigned"` // dispatch tasks assigned today
	PendingVerify int64   `json:"pending_verify"` // PENDING_VERIFY orders for the point
}

// DispatchService exposes recommendation / assignment / reassignment / carbon
// summarisation for the micro-circulation dispatch feature.
type DispatchService interface {
	// Recommend returns the Top-N (default 3) capacity-available recovery points
	// sorted by distance asc then remaining capacity desc.
	Recommend(lat, lng, weight float64, material string) ([]CandidatePoint, error)
	// Assign writes an ASSIGNED dispatch task during SubmitOrder. Returns
	// ErrNoAvailableRecoveryPoint when the capacity-available set is empty.
	Assign(orderID, userID uint64, lat, lng, weight float64, material string) (*model.DispatchTask, error)
	// Reassign performs a manual override: syncs the order's recovery_point_id
	// (one column) + appends a MANUAL_OVERRIDE task. It never touches the order
	// status, stock, carbon or points.
	Reassign(taskID, newPointID, operatorID uint64, note string) (*model.DispatchTask, error)
	// ComputeSavedCarbon applies the Q2 formula:
	//   max(0, (baseline_km - assigned_km)) * weightKg * TransportEmissionFactor
	ComputeSavedCarbon(baselineKm, assignedKm, weightKg float64, material string) float64
	// SumSavedCarbon sums the implicit carbon reduction across [from, to].
	SumSavedCarbon(from, to string) (float64, error)
	// GetByOrder returns the dispatch task bound to an order (for the C-end).
	GetByOrder(orderID uint64) (*model.DispatchTask, error)
	// Board aggregates the read-only load metrics per active recovery point.
	Board(date string) ([]PointLoad, error)
	// ListTasks returns paginated dispatch tasks, optionally filtered by status.
	ListTasks(page, pageSize int, status string) ([]model.DispatchTask, int64, error)
}

type dispatchService struct {
	locationSvc   LocationService
	carbonRepo    *repository.CarbonRepository
	dispatchRepo  *repository.DispatchTaskRepository
	recoveryRepo  *repository.RecoveryPointRepository
	recyclingRepo *repository.RecyclingOrderRepository
}

// NewDispatchService builds a DispatchService.
func NewDispatchService(
	locationSvc LocationService,
	carbonRepo *repository.CarbonRepository,
	dispatchRepo *repository.DispatchTaskRepository,
	recoveryRepo *repository.RecoveryPointRepository,
	recyclingRepo *repository.RecyclingOrderRepository,
) DispatchService {
	return &dispatchService{
		locationSvc:   locationSvc,
		carbonRepo:    carbonRepo,
		dispatchRepo:  dispatchRepo,
		recoveryRepo:  recoveryRepo,
		recyclingRepo: recyclingRepo,
	}
}

// recommendAll returns the full "capacity-available candidate set": every ACTIVE
// recovery point satisfying CurrentStockKg + weight <= CapacityPerDayKg, sorted
// by distance asc then remaining capacity desc. Used for both the Top-N preview
// and the Q2 baseline (max distance of this set).
func (s *dispatchService) recommendAll(lat, lng, weight float64, material string) ([]CandidatePoint, error) {
	points, err := s.locationSvc.Nearest(lat, lng, 0)
	if err != nil {
		return nil, err
	}
	cands := make([]CandidatePoint, 0, len(points))
	for _, p := range points {
		if p.CurrentStockKg+weight > p.CapacityPerDayKg {
			continue
		}
		// 材质匹配（R14 FE-9）：拿 PP 去的人不该被派到只收 PET 的点。
		// 判断规则见 model.RecoveryPoint.AcceptsMaterial——未登记、OTHER/MIXED
		// 一律放行，信息不足时不替用户做减法。
		if !p.AcceptsMaterial(material) {
			continue
		}
		// Nearest 一定带距离；但派单是按「最近」做分配决策的，一旦距离真的缺失，
		// 必须当成「最远」排到最后，而不是当成 0 米排到最前——后者会把订单派给
		// 一个距离未知的点位。
		dist := math.MaxFloat64 / 2
		if p.DistanceM != nil {
			dist = *p.DistanceM
		}
		cands = append(cands, CandidatePoint{
			PointID:     p.ID,
			Name:        p.Name,
			DistanceM:   dist,
			RemainingKg: p.CapacityPerDayKg - p.CurrentStockKg,
			Lat:         p.Lat,
			Lng:         p.Lng,
		})
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].DistanceM != cands[j].DistanceM {
			return cands[i].DistanceM < cands[j].DistanceM
		}
		return cands[i].RemainingKg > cands[j].RemainingKg
	})
	return cands, nil
}

// Recommend returns the Top-N capacity-available candidates.
func (s *dispatchService) Recommend(lat, lng, weight float64, material string) ([]CandidatePoint, error) {
	all, err := s.recommendAll(lat, lng, weight, material)
	if err != nil {
		return nil, err
	}
	return topN(all, defaultTopN), nil
}

// topN returns at most n leading elements of cands.
func topN(cands []CandidatePoint, n int) []CandidatePoint {
	if n <= 0 || n >= len(cands) {
		return cands
	}
	return cands[:n]
}

// maxDistanceKm returns the largest distance (km) among cands.
func maxDistanceKm(cands []CandidatePoint) float64 {
	max := 0.0
	for _, c := range cands {
		if c.DistanceM > max {
			max = c.DistanceM
		}
	}
	return max / 1000.0
}

// getTransportFactor resolves the transport emission factor for a material,
// falling back to 0.1 when no active coefficient exists or it is <= 0.
func (s *dispatchService) getTransportFactor(material string) float64 {
	if coeff, err := s.carbonRepo.GetCoefficientByMaterial(material); err == nil && coeff != nil {
		if coeff.TransportEmissionFactor > 0 {
			return coeff.TransportEmissionFactor
		}
	}
	return 0.1
}

// ComputeSavedCarbon applies the Q2 implicit-carbon formula.
func (s *dispatchService) ComputeSavedCarbon(baselineKm, assignedKm, weightKg float64, material string) float64 {
	factor := s.getTransportFactor(material)
	saved := (baselineKm - assignedKm) * weightKg * factor
	if saved < 0 {
		saved = 0
	}
	return saved
}

// Assign writes an ASSIGNED dispatch task bound to the order. The baseline is the
// max distance of the capacity-available set; the assigned point is the nearest.
func (s *dispatchService) Assign(orderID, userID uint64, lat, lng, weight float64, material string) (*model.DispatchTask, error) {
	all, err := s.recommendAll(lat, lng, weight, material)
	if err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return nil, errcode.ErrNoAvailableRecoveryPoint
	}
	baselineKm := maxDistanceKm(all)
	assignedKm := all[0].DistanceM / 1000.0
	saved := s.ComputeSavedCarbon(baselineKm, assignedKm, weight, material)

	snap, _ := json.Marshal(topN(all, defaultTopN))
	task := &model.DispatchTask{
		SourceType:        model.DispatchSourceRecycle,
		SourceOrderID:     orderID,
		UserID:            userID,
		OriginLat:         lat,
		OriginLng:         lng,
		AssignedPointID:   all[0].PointID,
		AssignedDistanceM: all[0].DistanceM,
		CandidateJSON:     string(snap),
		SavedCarbonKg:     saved,
		Status:            model.DispatchStatusAssigned,
	}
	if err := s.dispatchRepo.Create(task); err != nil {
		return nil, err
	}
	return task, nil
}

// Reassign performs a manual override. It only:
//  1. UPDATE recycling_orders SET recovery_point_id = ? (one column)
//  2. appends a MANUAL_OVERRIDE DispatchTask (recomputing the implicit carbon
//     for the operator-chosen point).
//
// It deliberately does NOT touch the order status, AdjustStockKg, carbon credit
// or points (iron rule #4).
func (s *dispatchService) Reassign(taskID, newPointID, operatorID uint64, note string) (*model.DispatchTask, error) {
	task, err := s.dispatchRepo.FindByID(taskID)
	if err != nil {
		return nil, err
	}
	point, err := s.recoveryRepo.FindByID(newPointID)
	if err != nil {
		return nil, err
	}
	order, err := s.recyclingRepo.FindByID(task.SourceOrderID)
	if err != nil {
		return nil, err
	}

	// 1) sync the order's recovery_point_id — one column only.
	if err := s.recyclingRepo.UpdateRecoveryPointID(order.ID, newPointID); err != nil {
		return nil, err
	}

	// 2) recompute the implicit carbon for the chosen point.
	all, err := s.recommendAll(task.OriginLat, task.OriginLng, order.WeightKg, order.MaterialType)
	if err != nil {
		return nil, err
	}
	baselineKm := maxDistanceKm(all)
	assignedKm := distanceKmToPoint(all, newPointID, s.locationSvc, task.OriginLat, task.OriginLng, point)
	saved := s.ComputeSavedCarbon(baselineKm, assignedKm, order.WeightKg, order.MaterialType)

	snap, _ := json.Marshal(topN(all, defaultTopN))
	if err := s.dispatchRepo.UpdateColumns(taskID, map[string]interface{}{
		"status":              model.DispatchStatusManualOverride,
		"operator_id":         operatorID,
		"note":                note,
		"assigned_point_id":   newPointID,
		"assigned_distance_m": assignedKm * 1000.0,
		"saved_carbon_kg":     saved,
		"candidate_json":      string(snap),
	}); err != nil {
		return nil, err
	}
	return s.dispatchRepo.FindByID(taskID)
}

// distanceKmToPoint returns the km distance to newPointID, preferring the value
// from the candidate set (so it matches the baseline口径) and falling back to a
// fresh haversine when the point is outside the capacity-available set.
func distanceKmToPoint(cands []CandidatePoint, pointID uint64, loc LocationService, originLat, originLng float64, point *model.RecoveryPoint) float64 {
	for _, c := range cands {
		if c.PointID == pointID {
			return c.DistanceM / 1000.0
		}
	}
	return loc.HaversineKm(originLat, originLng, point.Lat, point.Lng)
}

// SumSavedCarbon sums the implicit carbon reduction in [from, to] (Go-side sum).
func (s *dispatchService) SumSavedCarbon(from, to string) (float64, error) {
	rows, err := s.dispatchRepo.ListSavedCarbonRows(from, to)
	if err != nil {
		return 0, err
	}
	var sum float64
	for _, t := range rows {
		sum += t.SavedCarbonKg
	}
	return sum, nil
}

// GetByOrder returns the dispatch task bound to an order.
func (s *dispatchService) GetByOrder(orderID uint64) (*model.DispatchTask, error) {
	return s.dispatchRepo.FindByOrder(orderID)
}

// Board aggregates the read-only load metrics for every ACTIVE recovery point.
func (s *dispatchService) Board(date string) ([]PointLoad, error) {
	points, err := s.recoveryRepo.ListActive()
	if err != nil {
		return nil, err
	}
	loads := make([]PointLoad, 0, len(points))
	for _, p := range points {
		var loadPct float64
		if p.CapacityPerDayKg > 0 {
			loadPct = p.CurrentStockKg / p.CapacityPerDayKg
			if loadPct > 1 {
				loadPct = 1
			}
		}
		today, terr := s.dispatchRepo.CountAssignedTodayByPoint(p.ID)
		if terr != nil {
			today = 0
		}
		_, pending, perr := s.recyclingRepo.ListPendingByPoint(p.ID, 1, 1)
		if perr != nil {
			pending = 0
		}
		loads = append(loads, PointLoad{
			PointID:       p.ID,
			Name:          p.Name,
			LoadPct:       loadPct,
			TodayAssigned: today,
			PendingVerify: pending,
		})
	}
	return loads, nil
}

// ListTasks returns paginated dispatch tasks.
func (s *dispatchService) ListTasks(page, pageSize int, status string) ([]model.DispatchTask, int64, error) {
	return s.dispatchRepo.List(page, pageSize, status)
}
