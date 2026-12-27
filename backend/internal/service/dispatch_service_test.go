package service

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newDispatchDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	err = db.AutoMigrate(
		&model.RecoveryPoint{},
		&model.CarbonCoefficient{},
		&model.DispatchTask{},
	)
	require.NoError(t, err)
	return db
}

func seedDispatchPoints(t *testing.T, db *gorm.DB) {
	t.Helper()
	db.Create(&model.RecoveryPoint{
		Name:             "近点A",
		Lat:              31.001,
		Lng:              121.001,
		Status:           "ACTIVE",
		CurrentStockKg:   10,
		CapacityPerDayKg: 100,
	})
	db.Create(&model.RecoveryPoint{
		Name:             "远点B",
		Lat:              31.005,
		Lng:              121.005,
		Status:           "ACTIVE",
		CurrentStockKg:   10,
		CapacityPerDayKg: 100,
	})
	db.Create(&model.RecoveryPoint{
		Name:             "满点C",
		Lat:              31.002,
		Lng:              121.002,
		Status:           "ACTIVE",
		CurrentStockKg:   99,
		CapacityPerDayKg: 100,
	})
	db.Create(&model.CarbonCoefficient{
		MaterialType:            "PET",
		TransportEmissionFactor: 0.1,
		RecycleReductionFactor:  3.0,
		IsActive:                true,
	})
}

func TestDispatchComputeSavedCarbon(t *testing.T) {
	db := newDispatchDB(t)
	seedDispatchPoints(t, db)
	svc := buildDispatchSvc(t, db)
	saved := svc.ComputeSavedCarbon(10.0, 3.0, 5.0, "PET")
	require.InDelta(t, 3.5, saved, 0.01)
}

func TestDispatchComputeSavedCarbonNegativeClamps(t *testing.T) {
	db := newDispatchDB(t)
	seedDispatchPoints(t, db)
	svc := buildDispatchSvc(t, db)
	saved := svc.ComputeSavedCarbon(3.0, 10.0, 5.0, "PET")
	require.Equal(t, 0.0, saved)
}

func TestDispatchComputeSavedCarbonNoFactorFallsBack(t *testing.T) {
	db := newDispatchDB(t)
	svc := buildDispatchSvc(t, db)
	saved := svc.ComputeSavedCarbon(10.0, 5.0, 10.0, "UNKNOWN")
	require.InDelta(t, 5.0, saved, 0.01)
}

func TestDispatchTopN(t *testing.T) {
	cands := []CandidatePoint{
		{PointID: 1, DistanceM: 100},
		{PointID: 2, DistanceM: 200},
		{PointID: 3, DistanceM: 300},
	}
	result := topN(cands, 2)
	require.Len(t, result, 2)
	require.Equal(t, uint64(1), result[0].PointID)
	require.Equal(t, uint64(2), result[1].PointID)
	// n >= len → full slice
	require.Len(t, topN(cands, 10), 3)
}

func TestDispatchMaxDistanceKm(t *testing.T) {
	cands := []CandidatePoint{
		{DistanceM: 100},
		{DistanceM: 500},
		{DistanceM: 200},
	}
	require.InDelta(t, 0.5, maxDistanceKm(cands), 0.01)
}

func TestDispatchMaxDistanceKmEmpty(t *testing.T) {
	require.Equal(t, 0.0, maxDistanceKm(nil))
}

func TestDispatchRecommendOrdering(t *testing.T) {
	db := newDispatchDB(t)
	seedDispatchPoints(t, db)
	svc := buildDispatchSvc(t, db)
	cands, err := svc.Recommend(31.0, 121.0, 5.0, "PET")
	require.NoError(t, err)
	require.Len(t, cands, 2)
	require.Equal(t, "近点A", cands[0].Name)
	require.Equal(t, "远点B", cands[1].Name)
	require.Less(t, cands[0].DistanceM, cands[1].DistanceM)
}

func TestDispatchRecommendCapacityFilter(t *testing.T) {
	db := newDispatchDB(t)
	seedDispatchPoints(t, db)
	svc := buildDispatchSvc(t, db)
	cands, err := svc.Recommend(31.0, 121.0, 2.0, "PET")
	require.NoError(t, err)
	for _, c := range cands {
		require.NotEqual(t, "满点C", c.Name)
	}
}

func TestDispatchAssignWritesTask(t *testing.T) {
	db := newDispatchDB(t)
	seedDispatchPoints(t, db)
	svc := buildDispatchSvc(t, db)
	task, err := svc.Assign(1, 2, 31.0, 121.0, 5.0, "PET")
	require.NoError(t, err)
	require.NotNil(t, task)
	require.Equal(t, model.DispatchStatusAssigned, task.Status)
	require.Equal(t, "RECYCLE", task.SourceType)
	require.Equal(t, uint64(1), task.SourceOrderID)
	require.Equal(t, uint64(2), task.UserID)
	require.Greater(t, task.SavedCarbonKg, 0.0)
}

func TestDispatchAssignNoCapacityReturnsError(t *testing.T) {
	db := newDispatchDB(t)
	seedDispatchPoints(t, db)
	db.Model(&model.RecoveryPoint{}).Where("1=1").Update("current_stock_kg", 100.0)
	svc := buildDispatchSvc(t, db)
	_, err := svc.Assign(1, 2, 31.0, 121.0, 5.0, "PET")
	require.Error(t, err)
}

func TestDispatchBoardReturnsLoads(t *testing.T) {
	db := newDispatchDB(t)
	seedDispatchPoints(t, db)
	svc := buildDispatchSvc(t, db)
	db.Create(&model.DispatchTask{
		SourceType:        "RECYCLE",
		SourceOrderID:     99,
		UserID:            1,
		AssignedPointID:   1,
		AssignedDistanceM: 140,
		SavedCarbonKg:     0.5,
		Status:            model.DispatchStatusAssigned,
	})
	loads, err := svc.Board("2026-08-11")
	require.NoError(t, err)
	require.Len(t, loads, 3)
	for _, l := range loads {
		if l.PointID == 1 {
			require.Equal(t, "近点A", l.Name)
			require.InDelta(t, 0.1, l.LoadPct, 0.01)
			require.Equal(t, int64(1), l.TodayAssigned)
		}
	}
}

func TestDispatchGetByOrderReturnsTask(t *testing.T) {
	db := newDispatchDB(t)
	seedDispatchPoints(t, db)
	svc := buildDispatchSvc(t, db)
	task, err := svc.Assign(42, 1, 31.0, 121.0, 5.0, "PET")
	require.NoError(t, err)
	lookup, err := svc.GetByOrder(42)
	require.NoError(t, err)
	require.Equal(t, task.ID, lookup.ID)
}

func TestDispatchSumSavedCarbonSumsCorrectly(t *testing.T) {
	db := newDispatchDB(t)
	seedDispatchPoints(t, db)
	svc := buildDispatchSvc(t, db)
	db.Create(&model.DispatchTask{SourceType: "RECYCLE", SourceOrderID: 1, UserID: 1, AssignedPointID: 1, SavedCarbonKg: 1.5, Status: model.DispatchStatusAssigned})
	db.Create(&model.DispatchTask{SourceType: "RECYCLE", SourceOrderID: 2, UserID: 1, AssignedPointID: 1, SavedCarbonKg: 2.5, Status: model.DispatchStatusAssigned})
	sum, err := svc.SumSavedCarbon("2020-01-01", "2030-01-01")
	require.NoError(t, err)
	require.InDelta(t, 4.0, sum, 0.01)
}

func TestDispatchListTasksPagination(t *testing.T) {
	db := newDispatchDB(t)
	seedDispatchPoints(t, db)
	svc := buildDispatchSvc(t, db)
	for i := uint64(1); i <= 5; i++ {
		db.Create(&model.DispatchTask{SourceType: "RECYCLE", SourceOrderID: i, UserID: 1, AssignedPointID: 1, SavedCarbonKg: 1.0, Status: model.DispatchStatusAssigned})
	}
	tasks, total, err := svc.ListTasks(1, 2, "")
	require.NoError(t, err)
	require.Equal(t, int64(5), total)
	require.Len(t, tasks, 2)
	tasks, total, err = svc.ListTasks(2, 2, "")
	require.NoError(t, err)
	require.Len(t, tasks, 2)
	require.Equal(t, int64(5), total)
}

func TestDispatchListTasksStatusFilter(t *testing.T) {
	db := newDispatchDB(t)
	seedDispatchPoints(t, db)
	svc := buildDispatchSvc(t, db)
	db.Create(&model.DispatchTask{SourceType: "RECYCLE", SourceOrderID: 1, UserID: 1, AssignedPointID: 1, Status: model.DispatchStatusAssigned})
	db.Create(&model.DispatchTask{SourceType: "RECYCLE", SourceOrderID: 2, UserID: 1, AssignedPointID: 1, Status: model.DispatchStatusManualOverride})
	tasks, total, err := svc.ListTasks(1, 10, model.DispatchStatusAssigned)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, tasks, 1)
	tasks, total, err = svc.ListTasks(1, 10, model.DispatchStatusManualOverride)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
}

func TestDispatchDistanceKmToPointPrefersCandidate(t *testing.T) {
	cands := []CandidatePoint{{PointID: 1, DistanceM: 150}, {PointID: 2, DistanceM: 300}}
	point := &model.RecoveryPoint{ID: 1, Lat: 31.001, Lng: 121.001}
	loc := &stubLocationService{}
	dist := distanceKmToPoint(cands, 1, loc, 31.0, 121.0, point)
	require.InDelta(t, 0.15, dist, 0.001)
	require.False(t, loc.called)
}

func TestDispatchDistanceKmToPointFallback(t *testing.T) {
	cands := []CandidatePoint{{PointID: 1, DistanceM: 150}}
	point := &model.RecoveryPoint{ID: 99, Lat: 31.005, Lng: 121.005}
	loc := &stubLocationService{km: 0.56}
	dist := distanceKmToPoint(cands, 99, loc, 31.0, 121.0, point)
	require.InDelta(t, 0.56, dist, 0.01)
	require.True(t, loc.called)
}

func TestDispatchRecommendStableOrdering(t *testing.T) {
	db := newDispatchDB(t)
	db.Create(&model.RecoveryPoint{Name: "同距点A", Lat: 31.001, Lng: 121.001, Status: "ACTIVE", CurrentStockKg: 80, CapacityPerDayKg: 100})
	db.Create(&model.RecoveryPoint{Name: "同距点B", Lat: 31.001, Lng: 121.001, Status: "ACTIVE", CurrentStockKg: 50, CapacityPerDayKg: 100})
	svc := buildDispatchSvc(t, db)
	cands, err := svc.Recommend(31.0, 121.0, 10.0, "PET")
	require.NoError(t, err)
	require.Len(t, cands, 2)
	require.Equal(t, "同距点B", cands[0].Name)
	require.Equal(t, "同距点A", cands[1].Name)
	require.Greater(t, cands[0].RemainingKg, cands[1].RemainingKg)
}

func TestDispatchRecommendAllExcludesInactive(t *testing.T) {
	db := newDispatchDB(t)
	db.Create(&model.RecoveryPoint{Name: "活跃点", Lat: 31.001, Lng: 121.001, Status: "ACTIVE", CurrentStockKg: 10, CapacityPerDayKg: 100})
	db.Create(&model.RecoveryPoint{Name: "停用点", Lat: 31.001, Lng: 121.001, Status: "INACTIVE", CurrentStockKg: 10, CapacityPerDayKg: 100})
	svc := buildDispatchSvc(t, db)
	cands, err := svc.Recommend(31.0, 121.0, 5.0, "PET")
	require.NoError(t, err)
	require.Len(t, cands, 1)
	require.Equal(t, "活跃点", cands[0].Name)
}

func TestDispatchRecommendFiltersByAcceptedMaterial(t *testing.T) {
	db := newDispatchDB(t)
	// 近点只收 PET，远点只收 PP：拿 PP 的人必须被送到远点，
	// 而不是按距离就近派到一个到了却投不进去的点。
	db.Create(&model.RecoveryPoint{Name: "只收PET近点", Lat: 31.001, Lng: 121.001, Status: "ACTIVE", CurrentStockKg: 10, CapacityPerDayKg: 100, AcceptedMaterials: "PET"})
	db.Create(&model.RecoveryPoint{Name: "只收PP远点", Lat: 31.01, Lng: 121.01, Status: "ACTIVE", CurrentStockKg: 10, CapacityPerDayKg: 100, AcceptedMaterials: "PP"})
	svc := buildDispatchSvc(t, db)

	pp, err := svc.Recommend(31.0, 121.0, 5.0, "PP")
	require.NoError(t, err)
	require.Len(t, pp, 1)
	require.Equal(t, "只收PP远点", pp[0].Name)

	pet, err := svc.Recommend(31.0, 121.0, 5.0, "PET")
	require.NoError(t, err)
	require.Len(t, pet, 1)
	require.Equal(t, "只收PET近点", pet[0].Name)
}

func TestDispatchRecommendMaterialFilterFailsOpen(t *testing.T) {
	db := newDispatchDB(t)
	db.Create(&model.RecoveryPoint{Name: "只收PET", Lat: 31.001, Lng: 121.001, Status: "ACTIVE", CurrentStockKg: 10, CapacityPerDayKg: 100, AcceptedMaterials: "PET"})
	db.Create(&model.RecoveryPoint{Name: "未登记清单", Lat: 31.002, Lng: 121.002, Status: "ACTIVE", CurrentStockKg: 10, CapacityPerDayKg: 100})
	svc := buildDispatchSvc(t, db)

	// MIXED/OTHER/空/未知编码都不做减法：信息不足时宁可多给候选。
	for _, material := range []string{"MIXED", "OTHER", "", "PLA"} {
		cands, err := svc.Recommend(31.0, 121.0, 5.0, material)
		require.NoError(t, err, "material=%q", material)
		require.Len(t, cands, 2, "material=%q 不应被材质过滤掉点位", material)
	}

	// 未登记清单的点位对确定材质同样放行——未登记不等于不收。
	pp, err := svc.Recommend(31.0, 121.0, 5.0, "PP")
	require.NoError(t, err)
	require.Len(t, pp, 1)
	require.Equal(t, "未登记清单", pp[0].Name)
}

func buildDispatchSvc(t *testing.T, db *gorm.DB) DispatchService {
	t.Helper()
	locSvc := NewLocationService(repository.NewRecoveryPointRepository(db))
	carbonRepo := repository.NewCarbonRepository(db)
	dispatchRepo := repository.NewDispatchTaskRepository(db)
	recoveryRepo := repository.NewRecoveryPointRepository(db)
	recyclingRepo := repository.NewRecyclingOrderRepository(db)
	return NewDispatchService(locSvc, carbonRepo, dispatchRepo, recoveryRepo, recyclingRepo)
}

type stubLocationService struct {
	called bool
	km     float64
}

func (s *stubLocationService) HaversineKm(aLat, aLng, bLat, bLng float64) float64 {
	s.called = true
	return s.km
}

func (s *stubLocationService) Nearest(lat, lng float64, limit int) ([]RecoveryPointWithDist, error) {
	return nil, nil
}

func (s *stubLocationService) ListActive(limit int) ([]RecoveryPointWithDist, error) {
	return nil, nil
}
