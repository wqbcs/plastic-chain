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

// 排序第一关键字是「能不能当场核销」：更远但有人核销的点位排在更近但没人的之前。
// 代价是几百米，收益是用户这一趟能拿到积分（否则要再跑一趟）。
func TestDispatchRecommendPrefersVerifierReadyTier(t *testing.T) {
	db := newDispatchDB(t)
	seedDispatchPoints(t, db)
	// 近点A 100 米左右但没人能核销；远点B 更远，配了核验员。
	require.NoError(t, db.Model(&model.RecoveryPoint{}).Where("name = ?", "远点B").
		Updates(map[string]interface{}{"contact_phone": "13900000001", "manager_user_id": 16}).Error)

	svc := buildDispatchSvc(t, db)
	cands, err := svc.Recommend(31.0, 121.0, 5.0, "PET")
	require.NoError(t, err)
	require.Len(t, cands, 2)
	require.Equal(t, "远点B", cands[0].Name, "能核销的点位必须排在更近但没人核销的点位之前")
	require.True(t, cands[0].VerifierReady)
	require.False(t, cands[1].VerifierReady)
	require.Less(t, cands[1].DistanceM, cands[0].DistanceM, "前提校验：入口点位本身更近，优先级不是靠距离赢的")
}

// 全片点位都没有核验员时（真实库当前状态），排序必须退化为距离优先而不是变空：
// 派单不能因为「没人配账号」把订单卡住，那样用户连投递都做不了。
func TestDispatchRecommendFallsBackToDistanceWhenNoVerifierAnywhere(t *testing.T) {
	db := newDispatchDB(t)
	seedDispatchPoints(t, db)
	svc := buildDispatchSvc(t, db)
	cands, err := svc.Recommend(31.0, 121.0, 5.0, "PET")
	require.NoError(t, err)
	require.NotEmpty(t, cands)
	require.Equal(t, "近点A", cands[0].Name)
	for _, c := range cands {
		require.False(t, c.VerifierReady)
	}
}

// Assign 落库的推荐点必须与 Recommend 的头名一致：两处若各自排序，
// 界面上看到的推荐点与实际派单点就会对不上，而用户是照着界面走的。
func TestDispatchAssignUsesVerifierReadyHead(t *testing.T) {
	db := newDispatchDB(t)
	seedDispatchPoints(t, db)
	require.NoError(t, db.Model(&model.RecoveryPoint{}).Where("name = ?", "远点B").
		Updates(map[string]interface{}{"contact_phone": "13900000001", "manager_user_id": 16}).Error)

	svc := buildDispatchSvc(t, db)
	cands, err := svc.Recommend(31.0, 121.0, 5.0, "PET")
	require.NoError(t, err)

	var far model.RecoveryPoint
	require.NoError(t, db.Where("name = ?", "远点B").First(&far).Error)

	task, err := svc.Assign(1, 2, 0, 31.0, 121.0, 5.0, "PET")
	require.NoError(t, err)
	require.Equal(t, cands[0].PointID, task.AssignedPointID)
	require.Equal(t, far.ID, task.AssignedPointID)
}

// 核销优先只在步行半径内成立：站在门口的用户不能被派到 5 公里外「有人核销」的点位。
// 这是真实库跑出来的形状（兰工坪东门 0 米没人核销，演示点 5.1 公里配了人），
// 早先只按 VerifierReady 分级时，界面把用户送到 5 公里外，方向完全反了。
func TestDispatchRecommendVerifierPriorityRespectsWalkableRadius(t *testing.T) {
	db := newDispatchDB(t)
	seedDispatchPoints(t, db)
	// 把远点B 推到步行半径之外（约 5 公里），同时给它配核验员。
	require.NoError(t, db.Model(&model.RecoveryPoint{}).Where("name = ?", "远点B").Updates(map[string]interface{}{
		"lat": 31.05, "lng": 121.05, "contact_phone": "13900000001", "manager_user_id": 16,
	}).Error)

	svc := buildDispatchSvc(t, db)
	cands, err := svc.Recommend(31.0, 121.0, 5.0, "PET")
	require.NoError(t, err)
	require.NotEmpty(t, cands)
	require.Equal(t, "近点A", cands[0].Name, "超出步行半径的核销能力不值得用 5 公里去换")
	require.Greater(t, cands[1].DistanceM, float64(verifierFirstRadiusM))
}

// 半径内有人核销时必须压过更近但没人核销的点位（这正是「多走几步换当场结算」）。
func TestDispatchRecommendVerifierPriorityWithinWalkableRadius(t *testing.T) {
	db := newDispatchDB(t)
	seedDispatchPoints(t, db)
	require.NoError(t, db.Model(&model.RecoveryPoint{}).Where("name = ?", "远点B").
		Updates(map[string]interface{}{"contact_phone": "13900000001", "manager_user_id": 16}).Error)

	svc := buildDispatchSvc(t, db)
	cands, err := svc.Recommend(31.0, 121.0, 5.0, "PET")
	require.NoError(t, err)
	require.Greater(t, cands[0].DistanceM, cands[1].DistanceM, "前提：头名本来更远")
	require.LessOrEqual(t, cands[0].DistanceM, float64(verifierFirstRadiusM), "前提：仍在步行半径内")
	require.Equal(t, "远点B", cands[0].Name)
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
	task, err := svc.Assign(1, 2, 0, 31.0, 121.0, 5.0, "PET")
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
	_, err := svc.Assign(1, 2, 0, 31.0, 121.0, 5.0, "PET")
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
	task, err := svc.Assign(42, 1, 0, 31.0, 121.0, 5.0, "PET")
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

// TestDispatchBoard_RepoErrorPropagates pins the read failure contract: with a
// closed SQL handle the active-point query and the task list query must return
// the repo error, a nil slice and zero total, not a zeroed successful board.
func TestDispatchBoard_RepoErrorPropagates(t *testing.T) {
	db := newDispatchDB(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())
	svc := buildDispatchSvc(t, db)

	loads, err := svc.Board("2026-08-11")
	require.Error(t, err, "expected recovery point query error to propagate")
	require.Nil(t, loads)

	tasks, total, err := svc.ListTasks(1, 10, "")
	require.Error(t, err, "expected dispatch task query error to propagate")
	require.Nil(t, tasks)
	require.Zero(t, total)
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
