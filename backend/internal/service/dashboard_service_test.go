package service

import (
	"testing"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
)

// TestDashboardSnapshotShape seeds a representative dataset and verifies that
// BuildSnapshot shapes every metric correctly from the repositories.
func TestDashboardSnapshotShape(t *testing.T) {
	db := setupTestDB(t)

	userRepo := repository.NewUserRepository(db)
	for i := 0; i < 3; i++ {
		if err := userRepo.Create(&model.User{
			OpenID:   "dash_user_" + string(rune('a'+i)),
			Nickname: "U",
			Status:   "ACTIVE",
		}); err != nil {
			t.Fatalf("seed user: %v", err)
		}
	}

	recoveryRepo := repository.NewRecoveryPointRepository(db)
	if err := recoveryRepo.Create(&model.RecoveryPoint{Name: "P1", Status: "ACTIVE", CurrentStockKg: 10}); err != nil {
		t.Fatalf("seed point P1: %v", err)
	}
	if err := recoveryRepo.Create(&model.RecoveryPoint{Name: "P2", Status: "ACTIVE", CurrentStockKg: 30}); err != nil {
		t.Fatalf("seed point P2: %v", err)
	}
	// Inactive point must be excluded from the active count and the ranking board.
	if err := recoveryRepo.Create(&model.RecoveryPoint{Name: "P3", Status: "INACTIVE", CurrentStockKg: 99}); err != nil {
		t.Fatalf("seed point P3: %v", err)
	}

	orderRepo := repository.NewRecyclingOrderRepository(db)
	verified := []model.RecyclingOrder{
		{UserId: 1, MaterialType: "PET", WeightKg: 5, CarbonScore: 2, CarbonReductionKg: 2, CreatedAt: time.Now()},
		{UserId: 1, MaterialType: "PP", WeightKg: 3, CarbonScore: 1, CarbonReductionKg: 1, CreatedAt: time.Now()},
		{UserId: 2, MaterialType: "PET", WeightKg: 2, CarbonScore: 0.5, CarbonReductionKg: 0.5, CreatedAt: time.Now()},
	}
	for _, o := range verified {
		o2 := o
		if err := orderRepo.Create(&o2); err != nil {
			t.Fatalf("seed verified order: %v", err)
		}
		// RecyclingOrderRepository.Create forces PENDING_VERIFY; promote to VERIFIED.
		if err := orderRepo.UpdateStatus(o2.ID, "VERIFIED", nil); err != nil {
			t.Fatalf("promote order: %v", err)
		}
	}
	// A pending order must NOT count toward recycled weight/carbon or the verified sums.
	pending := model.RecyclingOrder{UserId: 1, WeightKg: 100, CarbonScore: 50, CreatedAt: time.Now()}
	if err := orderRepo.Create(&pending); err != nil {
		t.Fatalf("seed pending order: %v", err)
	}

	pointsRepo := repository.NewPointsTransactionRepository(db)
	if err := pointsRepo.Create(&model.PointsTransaction{UserID: 1, Amount: 50, Status: "DONE"}); err != nil {
		t.Fatalf("seed txn +50: %v", err)
	}
	if err := pointsRepo.Create(&model.PointsTransaction{UserID: 1, Amount: -20, Status: "DONE"}); err != nil {
		t.Fatalf("seed txn -20: %v", err)
	}

	svc := NewDashboardService(orderRepo, recoveryRepo, userRepo, pointsRepo)
	snap, err := svc.BuildSnapshot()
	if err != nil {
		t.Fatalf("BuildSnapshot failed: %v", err)
	}

	if snap.Type != "snapshot" {
		t.Fatalf("expected type 'snapshot', got %q", snap.Type)
	}
	if snap.Ts == 0 {
		t.Fatal("expected non-zero ts")
	}
	if snap.TotalRecycledKg != 10 {
		t.Fatalf("total recycled kg: expected 10, got %v", snap.TotalRecycledKg)
	}
	if snap.TotalCarbonKg != 3.5 {
		t.Fatalf("total carbon kg: expected 3.5, got %v", snap.TotalCarbonKg)
	}
	if snap.ActivePoints != 2 {
		t.Fatalf("active points: expected 2, got %v", snap.ActivePoints)
	}
	if snap.TodayOrders != 4 {
		t.Fatalf("today orders: expected 4 (3 verified + 1 pending), got %v", snap.TodayOrders)
	}
	if snap.TotalUsers != 3 {
		t.Fatalf("total users: expected 3, got %v", snap.TotalUsers)
	}
	if snap.PointsCirculated != 70 {
		t.Fatalf("points circulated: expected 70 (|50|+|-20|), got %v", snap.PointsCirculated)
	}

	if len(snap.RecoveryPoints) != 2 {
		t.Fatalf("ranking length: expected 2 active points, got %d", len(snap.RecoveryPoints))
	}
	if snap.RecoveryPoints[0].Name != "P2" || snap.RecoveryPoints[0].StockKg != 30 {
		t.Fatalf("ranking[0]: expected P2/30, got %+v", snap.RecoveryPoints[0])
	}
	if snap.RecoveryPoints[1].Name != "P1" || snap.RecoveryPoints[1].StockKg != 10 {
		t.Fatalf("ranking[1]: expected P1/10, got %+v", snap.RecoveryPoints[1])
	}
}

// TestDashboardSnapshotNorthStarUsesCalendarMonth 是北极星口径的守门测试：
// 月度循环重量必须只算「本自然月 + 已核验」，不能退化成累计量或用 created_at
// 之外的时间口径。造三条订单，只有一条属于本月且已核验。
func TestDashboardSnapshotNorthStarUsesCalendarMonth(t *testing.T) {
	db := setupTestDB(t)
	orderRepo := repository.NewRecyclingOrderRepository(db)

	// 本月：已核验，计入
	thisMonth := model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 7.5}
	if err := orderRepo.Create(&thisMonth); err != nil {
		t.Fatalf("seed this-month order: %v", err)
	}
	if err := orderRepo.UpdateStatus(thisMonth.ID, "VERIFIED", nil); err != nil {
		t.Fatalf("promote this-month order: %v", err)
	}

	// 上个月：已核验，但不属于本月 —— 只该进累计量，不该进月度北极星
	lastMonthAt := time.Now().AddDate(0, -1, 0)
	lastMonth := model.RecyclingOrder{UserId: 1, MaterialType: "HDPE", WeightKg: 40}
	if err := orderRepo.Create(&lastMonth); err != nil {
		t.Fatalf("seed last-month order: %v", err)
	}
	if err := db.Model(&model.RecyclingOrder{}).Where("id = ?", lastMonth.ID).
		Update("created_at", lastMonthAt).Error; err != nil {
		t.Fatalf("backdate last-month order: %v", err)
	}
	if err := orderRepo.UpdateStatus(lastMonth.ID, "VERIFIED", nil); err != nil {
		t.Fatalf("promote last-month order: %v", err)
	}

	// 本月但未核验：不进任何重量口径
	pending := model.RecyclingOrder{UserId: 2, MaterialType: "PP", WeightKg: 1000}
	if err := orderRepo.Create(&pending); err != nil {
		t.Fatalf("seed pending order: %v", err)
	}

	svc := NewDashboardService(
		orderRepo,
		repository.NewRecoveryPointRepository(db),
		repository.NewUserRepository(db),
		repository.NewPointsTransactionRepository(db),
	)
	snap, err := svc.BuildSnapshot()
	if err != nil {
		t.Fatalf("BuildSnapshot failed: %v", err)
	}

	if snap.MonthRecycledKg != 7.5 {
		t.Fatalf("month recycled kg: expected 7.5 (this month, verified only), got %v", snap.MonthRecycledKg)
	}
	if want := time.Now().Format("2006-01"); snap.MonthLabel != want {
		t.Fatalf("month label: expected %q, got %q", want, snap.MonthLabel)
	}
	// 累计量仍应含上月那 40kg —— 两个口径并存，不能互相顶替
	if snap.TotalRecycledKg != 47.5 {
		t.Fatalf("total recycled kg: expected 47.5 (all-time verified), got %v", snap.TotalRecycledKg)
	}
}
