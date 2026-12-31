package service

import (
	"testing"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
)

// TestDashboardSnapshot_RepoErrorPropagates pins the aggregate failure contract:
// with a closed SQL handle the first orderRepo query fails and BuildSnapshot must
// return the error and a nil snapshot, not a zero-filled snapshot.
func TestDashboardSnapshot_RepoErrorPropagates(t *testing.T) {
	db := setupTestDB(t)
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("underlying sql.DB: %v", err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatalf("close sqlDB: %v", err)
	}

	orderRepo := repository.NewRecyclingOrderRepository(db)
	recoveryRepo := repository.NewRecoveryPointRepository(db)
	userRepo := repository.NewUserRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	svc := NewDashboardService(orderRepo, recoveryRepo, userRepo, pointsRepo)

	snap, err := svc.BuildSnapshot()
	if err == nil {
		t.Fatal("expected order repo error to propagate, got nil err")
	}
	if snap != nil {
		t.Fatal("expected nil snapshot on failure")
	}
}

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

// TestDashboardSnapshotExcludesDemoOrders 守住两件事：
//  1. 演示单不进北极星、累计重量与碳 —— 否则对外宣称的核心指标里混着造数；
//  2. excluded_demo_kg 与 excluded_demo_carbon_kg 各是各的 —— 两个都叫 kg，
//     接错返回值时编译和大部分断言都不会响，只有实跑数字能看出来。
func TestDashboardSnapshotExcludesDemoOrders(t *testing.T) {
	db := setupTestDB(t)

	userRepo := repository.NewUserRepository(db)
	if err := userRepo.Create(&model.User{OpenID: "demo_scope_u", Nickname: "U", Status: "ACTIVE"}); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	recoveryRepo := repository.NewRecoveryPointRepository(db)
	if err := recoveryRepo.Create(&model.RecoveryPoint{Name: "P", Status: "ACTIVE"}); err != nil {
		t.Fatalf("seed point: %v", err)
	}
	pointsRepo := repository.NewPointsTransactionRepository(db)
	orderRepo := repository.NewRecyclingOrderRepository(db)

	seedVerified := func(source string, weight, carbon float64) {
		o := model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: weight, CarbonReductionKg: carbon, DataSource: source, CreatedAt: time.Now()}
		if err := orderRepo.Create(&o); err != nil {
			t.Fatalf("seed order: %v", err)
		}
		if err := orderRepo.UpdateStatus(o.ID, "VERIFIED", nil); err != nil {
			t.Fatalf("promote order: %v", err)
		}
	}
	seedVerified(model.DataSourceReal, 6, 2)
	seedVerified(model.DataSourceDemo, 20, 9)

	svc := NewDashboardService(orderRepo, recoveryRepo, userRepo, pointsRepo)
	snap, err := svc.BuildSnapshot()
	if err != nil {
		t.Fatalf("BuildSnapshot failed: %v", err)
	}

	if snap.TotalRecycledKg != 6 {
		t.Fatalf("total recycled kg 只算真实订单：expected 6, got %v", snap.TotalRecycledKg)
	}
	if snap.MonthRecycledKg != 6 {
		t.Fatalf("month kg 只算真实订单：expected 6, got %v", snap.MonthRecycledKg)
	}
	if snap.TotalCarbonKg != 2 {
		t.Fatalf("carbon kg 只算真实订单：expected 2, got %v", snap.TotalCarbonKg)
	}
	if snap.ExcludedDemoOrders != 1 {
		t.Fatalf("excluded orders: expected 1, got %v", snap.ExcludedDemoOrders)
	}
	if snap.ExcludedDemoKg != 20 {
		t.Fatalf("excluded kg 是重量不是碳：expected 20, got %v", snap.ExcludedDemoKg)
	}
	if snap.ExcludedDemoCarbon != 9 {
		t.Fatalf("excluded carbon: expected 9, got %v", snap.ExcludedDemoCarbon)
	}

	// 12 个月序列同样不能含演示单：整块图都得是真实口径，否则柱子和上面的数打架
	var seriesTotal float64
	for _, p := range snap.MonthSeries {
		seriesTotal += p.Kg
	}
	if seriesTotal != 6 {
		t.Fatalf("month series 只算真实订单：expected 6, got %v", seriesTotal)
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

	// 上个月：已核验，但不属于本月 —— 只该进累计量，不该进月度北极星。
	// 不能用 time.Now().AddDate(0,-1,0)：月末（如 12/31）退一个月会落到不存在的
	// 11/31，被 Go 归一化成 12/1，反而落进本月窗口。这里直接取上个月月中某天，
	// 每个自然月都存在，规避 AddDate 跨月归一化滚动（与 period.TrailingMonths 同思路）。
	now := time.Now()
	lastMonthAt := time.Date(now.Year(), now.Month()-1, 15, 12, 0, 0, 0, now.Location())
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

// TestDashboardMonthSeriesBucketsByCardinality 守北极星序列的分桶：
// 12 个点、升序、当月结尾、空月为 0，且跨月订单落在正确的桶里。
// 序列错一位的后果是「趋势看起来在涨」而实际在跌 —— 比没有序列更危险。
func TestDashboardMonthSeriesBucketsByCardinality(t *testing.T) {
	db := setupTestDB(t)
	orderRepo := repository.NewRecyclingOrderRepository(db)

	seed := func(weight float64, createdAt time.Time) {
		o := model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: weight}
		if err := orderRepo.Create(&o); err != nil {
			t.Fatalf("seed order: %v", err)
		}
		if err := db.Model(&model.RecyclingOrder{}).Where("id = ?", o.ID).
			Update("created_at", createdAt).Error; err != nil {
			t.Fatalf("backdate order: %v", err)
		}
		if err := orderRepo.UpdateStatus(o.ID, "VERIFIED", nil); err != nil {
			t.Fatalf("promote order: %v", err)
		}
	}

	now := time.Now()
	thisMonth := time.Date(now.Year(), now.Month(), 1, 9, 0, 0, 0, time.Local)
	lastMonth := thisMonth.AddDate(0, -1, 0)
	twoBack := thisMonth.AddDate(0, -2, 0)

	seed(4.0, thisMonth) // 当月
	seed(2.5, lastMonth) // 上月
	seed(1.5, twoBack)   // 上上月

	// seed 会把订单 promote 成 VERIFIED；未核验的情况单独造一条：
	pending := model.RecyclingOrder{UserId: 2, MaterialType: "PP", WeightKg: 500}
	if err := orderRepo.Create(&pending); err != nil {
		t.Fatalf("seed pending: %v", err)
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

	if len(snap.MonthSeries) != MonthSeriesMonths {
		t.Fatalf("series length = %d, want %d", len(snap.MonthSeries), MonthSeriesMonths)
	}
	last := snap.MonthSeries[len(snap.MonthSeries)-1]
	if last.Month != snap.MonthLabel {
		t.Fatalf("series ends at %s but month_label is %s", last.Month, snap.MonthLabel)
	}
	if last.Kg != snap.MonthRecycledKg {
		t.Fatalf("series current month %v ≠ north star %v — 两处口径必须同源", last.Kg, snap.MonthRecycledKg)
	}

	kg := map[string]float64{}
	for _, p := range snap.MonthSeries {
		kg[p.Month] = p.Kg
	}
	if got := kg[thisMonth.Format("2006-01")]; got != 4 {
		t.Fatalf("this month = %v, want 4", got)
	}
	if got := kg[lastMonth.Format("2006-01")]; got != 2.5 {
		t.Fatalf("last month = %v, want 2.5", got)
	}
	if got := kg[twoBack.Format("2006-01")]; got != 1.5 {
		t.Fatalf("two months back = %v, want 1.5", got)
	}
	// 中间那几个空月必须是 0，不是缺项
	for _, p := range snap.MonthSeries {
		if p.Month != thisMonth.Format("2006-01") && p.Month != lastMonth.Format("2006-01") && p.Month != twoBack.Format("2006-01") {
			if p.Kg != 0 {
				t.Fatalf("month %s should be 0, got %v", p.Month, p.Kg)
			}
		}
	}
}

// TestDashboardSnapshotSeriesStartedMonth 守的是「空月和未开始别混为一谈」。
// 月度序列固定 12 个桶，平台没跑起来的那几个月也是 0 —— 图上和「零回收」长得一模一样。
// 这条断言保证快照会告诉前端「从哪个月起才真的有记录」。
func TestDashboardSnapshotSeriesStartedMonth(t *testing.T) {
	db := setupTestDB(t)
	orderRepo := repository.NewRecyclingOrderRepository(db)
	recoveryRepo := repository.NewRecoveryPointRepository(db)
	userRepo := repository.NewUserRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	svc := NewDashboardService(orderRepo, recoveryRepo, userRepo, pointsRepo)

	// 一条已核验订单都没有：起点必须是空串，前端据此不显示注解（而不是显示「数据始于 0001-01」）
	empty, err := svc.BuildSnapshot()
	if err != nil {
		t.Fatalf("BuildSnapshot (empty): %v", err)
	}
	if empty.SeriesStartedMonth != "" {
		t.Fatalf("series_started_month = %q, want empty when no verified orders", empty.SeriesStartedMonth)
	}

	// 五个月前的一笔已核验订单：起点应精确等于那个自然月
	fiveBackAt := time.Now().AddDate(0, -5, 0)
	old := model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 3}
	if err := orderRepo.Create(&old); err != nil {
		t.Fatalf("seed old order: %v", err)
	}
	if err := db.Model(&model.RecyclingOrder{}).Where("id = ?", old.ID).
		Update("created_at", fiveBackAt).Error; err != nil {
		t.Fatalf("backdate old order: %v", err)
	}
	if err := orderRepo.UpdateStatus(old.ID, "VERIFIED", nil); err != nil {
		t.Fatalf("promote old order: %v", err)
	}

	// 一笔更新的订单不该改变起点：起点看的是最早那条，不是最近那条
	recent := model.RecyclingOrder{UserId: 1, MaterialType: "PP", WeightKg: 1}
	if err := orderRepo.Create(&recent); err != nil {
		t.Fatalf("seed recent order: %v", err)
	}
	if err := orderRepo.UpdateStatus(recent.ID, "VERIFIED", nil); err != nil {
		t.Fatalf("promote recent order: %v", err)
	}

	snap, err := svc.BuildSnapshot()
	if err != nil {
		t.Fatalf("BuildSnapshot: %v", err)
	}
	want := fiveBackAt.Format("2006-01")
	if snap.SeriesStartedMonth != want {
		t.Fatalf("series_started_month = %q, want %q", snap.SeriesStartedMonth, want)
	}
	// 起点必须落在序列里，否则前端拿它去标注会找不到对应刻度
	found := false
	for _, p := range snap.MonthSeries {
		if p.Month == snap.SeriesStartedMonth {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("started month %q 不在 month_series 里", snap.SeriesStartedMonth)
	}
}
