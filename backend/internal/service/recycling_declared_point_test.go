package service

import (
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"gorm.io/gorm"
)

// ============================================================================
// 「用户已经在附近回收点页选好了点」——落单时到底尊重不尊重这个选择
//
// 断链的形态不是报错，而是更坏的东西：用户在 A 点门口把料交出去，订单却被
// 一次纯坐标排序挂到了 B 点。A 点的核验员在队列里看不到这一单（队列按点位
// 过滤），收了的料核不动，两小时后自动关闭、积分归零。
//
// 所以这里要钉住两件事：
//  1. 选中的点只要还收得动（ACTIVE + 材质受支持 + 当日容量够），订单必须落在它上面，
//     哪怕派单排序本来会选另一个更「近」或「有人核销」的点；
//  2. 选中的点已经收不动时，不能把订单硬挂上去（那等于让用户白跑），而是改派
//     到一个仍然可用的点，并把归属如实记为 dispatch。
// ============================================================================

type declaredPointFixture struct {
	db         *gorm.DB
	svc        RecyclingService
	userID     uint64
	nearPoint  *model.RecoveryPoint // 派单排序会优先选它
	chosenNear *model.RecoveryPoint // 用户选的点（可收，但排序上不占优）
}

func newDeclaredPointFixture(t *testing.T) *declaredPointFixture {
	t.Helper()
	db := setupTestDB(t)
	// setupTestDB 只建回收订单这一圈的表；派单记录要单独建，否则「派单记录落在
	// 同一个点」这条断言会因为缺表而失败，而不是因为逻辑错。
	if err := db.AutoMigrate(&model.DispatchTask{}); err != nil {
		t.Fatalf("migrate dispatch_tasks: %v", err)
	}
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	recyclingRepo := repository.NewRecyclingOrderRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	recoveryRepo := repository.NewRecoveryPointRepository(db)

	dispatchSvc := NewDispatchService(
		NewLocationService(recoveryRepo), carbonRepo,
		repository.NewDispatchTaskRepository(db), recoveryRepo, recyclingRepo,
	)
	svc := NewRecyclingService(
		recyclingRepo, userRepo, carbonRepo, recoveryRepo, pointsRepo,
		nil, nil, nil, nil, nil, dispatchSvc, nil, nil, db,
	)

	u := &model.User{OpenID: "declared_point_user", Nickname: "选点用户", Status: "ACTIVE"}
	if err := userRepo.Create(u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	// 两个都能收 PET、容量都够的点：near 更近（派单会选它），chosen 稍远。
	near := &model.RecoveryPoint{
		Name: "派单首选点", Address: "近路1号", Lat: 30.0, Lng: 120.0,
		Status: "ACTIVE", CapacityPerDayKg: 1000, CurrentStockKg: 1,
		AcceptedMaterials: "PET,HDPE",
	}
	if err := db.Create(near).Error; err != nil {
		t.Fatalf("create near point: %v", err)
	}
	chosen := &model.RecoveryPoint{
		Name: "用户选中点", Address: "远一点路1号", Lat: 30.02, Lng: 120.02,
		Status: "ACTIVE", CapacityPerDayKg: 1000, CurrentStockKg: 1,
		AcceptedMaterials: "PET,HDPE",
	}
	if err := db.Create(chosen).Error; err != nil {
		t.Fatalf("create chosen point: %v", err)
	}
	return &declaredPointFixture{db: db, svc: svc, userID: u.ID, nearPoint: near, chosenNear: chosen}
}

func TestSubmitOrder_HonorsChosenPointEvenWhenDispatchWouldPickAnother(t *testing.T) {
	f := newDeclaredPointFixture(t)

	order, err := f.svc.SubmitOrder(f.userID, model.RecyclingOrderCreateRequest{
		MaterialType: "PET",
		WeightKg:     2.0,
		// origin 就在派单首选点旁边：纯排序一定选 nearPoint
		OriginLat:       f.nearPoint.Lat,
		OriginLng:       f.nearPoint.Lng,
		RecoveryPointID: f.chosenNear.ID,
	})
	if err != nil {
		t.Fatalf("SubmitOrder: %v", err)
	}
	if order.RecoveryPointID != f.chosenNear.ID {
		t.Fatalf("期望落在用户选中的点位 %d，实际 %d（用户会在 A 点门口交料、单子挂到 B 点）",
			f.chosenNear.ID, order.RecoveryPointID)
	}
	if order.PointAttribution != model.AttributionDeclared {
		t.Fatalf("期望归属为 DECLARED，实际 %s", order.PointAttribution)
	}
}

// 派单记录必须和订单说同一件事。否则 C 端拿 dispatch.assigned_point_id 与
// 入口带进来的点位一比对，就会弹「已改派到 X」，而用户其实就站在自己选的点门口。
func TestSubmitOrder_WritesDispatchTaskOnTheSamePointUserChose(t *testing.T) {
	f := newDeclaredPointFixture(t)

	order, err := f.svc.SubmitOrder(f.userID, model.RecyclingOrderCreateRequest{
		MaterialType:    "PET",
		WeightKg:        2.0,
		OriginLat:       f.nearPoint.Lat,
		OriginLng:       f.nearPoint.Lng,
		RecoveryPointID: f.chosenNear.ID,
	})
	if err != nil {
		t.Fatalf("SubmitOrder: %v", err)
	}
	var task model.DispatchTask
	if err := f.db.Where("source_order_id = ?", order.ID).First(&task).Error; err != nil {
		t.Fatalf("派单记录未写出: %v", err)
	}
	if task.AssignedPointID != f.chosenNear.ID {
		t.Fatalf("派单记录应落在用户选中的点位 %d，实际 %d（前端会误报已改派）",
			f.chosenNear.ID, task.AssignedPointID)
	}
}

func TestSubmitOrder_FallsBackToDispatchWhenChosenPointIsFull(t *testing.T) {	f := newDeclaredPointFixture(t)

	// 把用户选中的点塞满当日容量：它此刻已经收不动了。
	if err := f.db.Model(&model.RecoveryPoint{}).Where("id = ?", f.chosenNear.ID).
		Update("current_stock_kg", 1000).Error; err != nil {
		t.Fatalf("fill chosen point: %v", err)
	}

	order, err := f.svc.SubmitOrder(f.userID, model.RecyclingOrderCreateRequest{
		MaterialType:    "PET",
		WeightKg:        2.0,
		OriginLat:       f.nearPoint.Lat,
		OriginLng:       f.nearPoint.Lng,
		RecoveryPointID: f.chosenNear.ID,
	})
	if err != nil {
		t.Fatalf("SubmitOrder: %v", err)
	}
	if order.RecoveryPointID != f.nearPoint.ID {
		t.Fatalf("选中点已满时应改派到仍可用的点 %d，实际 %d", f.nearPoint.ID, order.RecoveryPointID)
	}
	if order.PointAttribution != model.AttributionDispatch {
		t.Fatalf("改派后归属应为 DISPATCH，实际 %s", order.PointAttribution)
	}
}

func TestSubmitOrder_FallsBackToDispatchWhenChosenPointDoesNotAcceptMaterial(t *testing.T) {
	f := newDeclaredPointFixture(t)

	// 只收 HDPE 的点被用户选了，但他交的是 PET。
	if err := f.db.Model(&model.RecoveryPoint{}).Where("id = ?", f.chosenNear.ID).
		Update("accepted_materials", "HDPE").Error; err != nil {
		t.Fatalf("restrict chosen point: %v", err)
	}

	order, err := f.svc.SubmitOrder(f.userID, model.RecyclingOrderCreateRequest{
		MaterialType:    "PET",
		WeightKg:        2.0,
		OriginLat:       f.nearPoint.Lat,
		OriginLng:       f.nearPoint.Lng,
		RecoveryPointID: f.chosenNear.ID,
	})
	if err != nil {
		t.Fatalf("SubmitOrder: %v", err)
	}
	if order.RecoveryPointID == f.chosenNear.ID {
		t.Fatalf("不收 PET 的点不该被挂单，实际仍落在 %d", order.RecoveryPointID)
	}
	if order.RecoveryPointID != f.nearPoint.ID {
		t.Fatalf("应改派到收 PET 的点 %d，实际 %d", f.nearPoint.ID, order.RecoveryPointID)
	}
}

func TestDispatchIsCandidateMatchesRecommendationSet(t *testing.T) {
	db := setupTestDB(t)
	recoveryRepo := repository.NewRecoveryPointRepository(db)
	svc := NewDispatchService(
		NewLocationService(recoveryRepo), repository.NewCarbonRepository(db),
		repository.NewDispatchTaskRepository(db), recoveryRepo,
		repository.NewRecyclingOrderRepository(db),
	)
	active := &model.RecoveryPoint{
		Name: "可收点", Lat: 30.0, Lng: 120.0, Status: "ACTIVE",
		CapacityPerDayKg: 100, CurrentStockKg: 1, AcceptedMaterials: "PET",
	}
	inactive := &model.RecoveryPoint{
		Name: "停用点", Lat: 30.001, Lng: 120.001, Status: "INACTIVE",
		CapacityPerDayKg: 100, CurrentStockKg: 0, AcceptedMaterials: "PET",
	}
	for _, p := range []*model.RecoveryPoint{active, inactive} {
		if err := db.Create(p).Error; err != nil {
			t.Fatalf("create point: %v", err)
		}
	}

	ok, err := svc.IsCandidate(active.ID, 30.0, 120.0, 2.0, "PET")
	if err != nil || !ok {
		t.Fatalf("ACTIVE 且容量够的点应算候选，got ok=%v err=%v", ok, err)
	}
	ok, err = svc.IsCandidate(inactive.ID, 30.0, 120.0, 2.0, "PET")
	if err != nil || ok {
		t.Fatalf("停用点不该算候选，got ok=%v err=%v", ok, err)
	}
	ok, err = svc.IsCandidate(0, 30.0, 120.0, 2.0, "PET")
	if err != nil || ok {
		t.Fatalf("空点位 id 不该算候选，got ok=%v err=%v", ok, err)
	}
}
