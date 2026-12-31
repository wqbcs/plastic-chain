package repository

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupRecyclingDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.RecyclingOrder{}, &model.RecoveryPoint{}))
	return db
}

func TestRecyclingOrder_Create(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)

	order := &model.RecyclingOrder{
		UserId:     1,
		MaterialType: "PET",
		WeightKg:   5.0,
	}
	require.NoError(t, repo.Create(order))
	require.NotZero(t, order.ID)
	require.Equal(t, "PENDING_VERIFY", order.Status)
}

func TestRecyclingOrder_FindByID_Success(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)

	order := &model.RecyclingOrder{UserId: 1, MaterialType: "HDPE", WeightKg: 3.0}
	require.NoError(t, repo.Create(order))

	got, err := repo.FindByID(order.ID)
	require.NoError(t, err)
	require.Equal(t, order.ID, got.ID)
	require.Equal(t, "HDPE", got.MaterialType)
}

func TestRecyclingOrder_FindByID_NotFound(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)

	_, err := repo.FindByID(99999)
	require.Error(t, err)
}

func TestRecyclingOrder_UpdateStatus(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)

	order := &model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 2.0}
	require.NoError(t, repo.Create(order))

	require.NoError(t, repo.UpdateStatus(order.ID, "VERIFIED", nil))

	got, _ := repo.FindByID(order.ID)
	require.Equal(t, "VERIFIED", got.Status)
}

func TestRecyclingOrder_ListByUserID(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)

	repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 1.0})
	repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "HDPE", WeightKg: 2.0})
	repo.Create(&model.RecyclingOrder{UserId: 2, MaterialType: "PP", WeightKg: 3.0})

	orders, total, err := repo.FindByUserID(1, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Len(t, orders, 2)
}

func TestRecyclingOrder_FindByVerifyCode(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 1.0, VerifyCode: "VC001"})

	got, err := repo.FindByVerifyCode("VC001")
	require.NoError(t, err)
	require.Equal(t, "VC001", got.VerifyCode)
}

func TestRecyclingOrder_FindByVerifyCode_NotFound(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)

	_, err := repo.FindByVerifyCode("NONEXIST")
	require.Error(t, err)
}

func TestRecyclingOrder_ListRecent_MixedStatus(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 1.0})
	repo.Create(&model.RecyclingOrder{UserId: 2, MaterialType: "PET", WeightKg: 2.0})
	repo.Create(&model.RecyclingOrder{UserId: 3, MaterialType: "PET", WeightKg: 3.0})
	repo.UpdateStatus(1, "VERIFIED", nil)
	repo.UpdateStatus(2, "EXPIRED", nil)
	// 3 号留在 PENDING_VERIFY

	recent, err := repo.ListRecent(5)
	require.NoError(t, err)
	require.Len(t, recent, 3)

	// 关键：不分状态。如果这里只返回 VERIFIED，看板那张表就会和核验漏斗自相矛盾
	statuses := map[string]bool{}
	for _, o := range recent {
		statuses[o.Status] = true
	}
	require.True(t, statuses["PENDING_VERIFY"])
	require.True(t, statuses["VERIFIED"])
	require.True(t, statuses["EXPIRED"])
}

func TestRecyclingOrder_ListRecent_LimitAndOrder(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	for i := 1; i <= 7; i++ {
		require.NoError(t, repo.Create(&model.RecyclingOrder{UserId: uint64(i), MaterialType: "PET", WeightKg: float64(i)}))
	}

	recent, err := repo.ListRecent(3)
	require.NoError(t, err)
	require.Len(t, recent, 3)
	// 最新的在前：7/6/5
	require.Equal(t, uint64(7), recent[0].UserId)
	require.Equal(t, uint64(5), recent[2].UserId)

	// limit 非法时回落 5，不至于返回全表
	recent, err = repo.ListRecent(0)
	require.NoError(t, err)
	require.Len(t, recent, 5)
}

func TestRecyclingOrder_CountByStatus(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	// 现实分布：几单核验通过、几单超时关闭、一单驳回、一单还在队列里
	repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 1.0})
	repo.Create(&model.RecyclingOrder{UserId: 2, MaterialType: "PET", WeightKg: 1.0})
	repo.Create(&model.RecyclingOrder{UserId: 3, MaterialType: "PET", WeightKg: 1.0})
	repo.UpdateStatus(1, "VERIFIED", nil)
	repo.UpdateStatus(2, "VERIFIED", nil)
	repo.UpdateStatus(3, "EXPIRED", nil)
	repo.Create(&model.RecyclingOrder{UserId: 4, MaterialType: "HDPE", WeightKg: 2.0})
	repo.UpdateStatus(4, "REJECTED", nil)

	counts, err := repo.CountByStatus()
	require.NoError(t, err)
	require.Equal(t, int64(2), counts["VERIFIED"])
	require.Equal(t, int64(1), counts["EXPIRED"])
	require.Equal(t, int64(1), counts["REJECTED"])
	// 库里没有出现过的状态不返回（调用方按已知枚举补 0），
	// 这样「一条都没驳回」与「没查到这个状态」不会被混成同一件事
	_, hasPending := counts["PENDING_VERIFY"]
	require.False(t, hasPending)
}

func TestRecyclingOrder_CountByStatus_Empty(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)

	counts, err := repo.CountByStatus()
	require.NoError(t, err)
	require.Empty(t, counts)
	// 必须是可用（非 nil）的空 map：前端拿到 null 会解读成「接口没取到」
	require.NotNil(t, counts)
}

func TestRecyclingOrder_CountPending(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 1.0})
	repo.Create(&model.RecyclingOrder{UserId: 2, MaterialType: "HDPE", WeightKg: 2.0})
	repo.UpdateStatus(1, "VERIFIED", nil)

	count, err := repo.CountPending()
	require.NoError(t, err)
	require.Equal(t, int64(1), count)
}

func TestRecyclingOrder_RejectOrder(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 1.0, VerifyCode: "VC001"})

	err := repo.RejectOrder("VC001", "质量不合格", "WEIGHT_DIFF")
	require.NoError(t, err)

	got, _ := repo.FindByID(1)
	require.Equal(t, "REJECTED", got.Status)
	require.Equal(t, "质量不合格", got.Notes)
	require.Equal(t, "WEIGHT_DIFF", got.RejectReasonCode)
}

func TestRecyclingOrder_RejectOrder_NotFound(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)

	err := repo.RejectOrder("NONEXIST", "test", "")
	require.Error(t, err)
}

func TestRecyclingOrder_ListPendingReachableByPoint(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	db.Exec("ALTER TABLE recycling_orders ADD COLUMN recovery_point_id BIGINT UNSIGNED DEFAULT 0")
	repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 1.0, RecoveryPointID: 10})
	repo.Create(&model.RecyclingOrder{UserId: 2, MaterialType: "HDPE", WeightKg: 2.0, RecoveryPointID: 10})


	orders, total, err := repo.ListPendingReachableByPoint(10, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Len(t, orders, 2)
}

// 未指定点位的单必须出现在点位队列里，否则它谁也核不动，只能等超时被系统关掉。
// 但别的点位的单不能被捎带进来 —— 那是「看到别人的料」。
func TestRecyclingOrder_ListPendingReachableIncludesUnassigned(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	// 点位 99 真实存在：否则外键约束会让这条造不出来，"别人的料"就没被测到。
	require.NoError(t, db.Create(&model.RecoveryPoint{ID: 99, Name: "别家点位", Status: "ACTIVE"}).Error)

	require.NoError(t, repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 1.0, RecoveryPointID: 10}))
	require.NoError(t, repo.Create(&model.RecyclingOrder{UserId: 2, MaterialType: "PET", WeightKg: 1.0, RecoveryPointID: 0}))
	require.NoError(t, repo.Create(&model.RecyclingOrder{UserId: 3, MaterialType: "PET", WeightKg: 1.0, RecoveryPointID: 99}))
	// 已核销的未归属单不回流到队列（repo.Create 会强制 PENDING_VERIFY，所以这里直写）
	require.NoError(t, db.Create(&model.RecyclingOrder{UserId: 4, MaterialType: "PET", WeightKg: 1.0, RecoveryPointID: 0, Status: "VERIFIED"}).Error)

	orders, total, err := repo.ListPendingReachableByPoint(10, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Len(t, orders, 2)
	seen := map[uint64]bool{}
	for _, o := range orders {
		seen[o.RecoveryPointID] = true
	}
	require.True(t, seen[10], "本点位单必须在队列里")
	require.True(t, seen[0], "未归属单必须在队列里")
	require.False(t, seen[99], "别的点位的单不能被捎带进来")
}
func TestRecyclingOrder_ListByStatus(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 1.0})
	repo.Create(&model.RecyclingOrder{UserId: 2, MaterialType: "HDPE", WeightKg: 2.0})
	repo.UpdateStatus(1, "VERIFIED", nil)

	orders, total, err := repo.ListByStatus("VERIFIED", 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, orders, 1)
}

func TestRecyclingOrder_UpdateRecoveryPointID(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	db.Exec("ALTER TABLE recycling_orders ADD COLUMN recovery_point_id BIGINT UNSIGNED DEFAULT 0")
	repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 1.0})

	err := repo.UpdateRecoveryPointID(1, 99)
	require.NoError(t, err)

	got, _ := repo.FindByID(1)
	require.Equal(t, uint64(99), got.RecoveryPointID)
}

func TestRecyclingOrder_SumVerified(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 5.0, CarbonReductionKg: 2.5})
	repo.Create(&model.RecyclingOrder{UserId: 2, MaterialType: "HDPE", WeightKg: 3.0, CarbonReductionKg: 1.5})
	repo.UpdateStatus(1, "VERIFIED", nil)
	repo.UpdateStatus(2, "VERIFIED", nil)

	weight, carbon, err := repo.SumVerified()
	require.NoError(t, err)
	require.InDelta(t, 8.0, weight, 0.01)
	require.InDelta(t, 4.0, carbon, 0.01)
}

// 演示/测试单不能进业务口径：累计重量与碳都只算真实订单。
// 实测背景：dev 库 43.20 kg 里 24.30 kg 是 DEMO 单，直接对外展示等于拿造数当成绩。
func TestRecyclingOrder_SumVerified_ExcludesNonRealSource(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)

	real := &model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 5.0, CarbonReductionKg: 2.5, DataSource: model.DataSourceReal}
	demo := &model.RecyclingOrder{UserId: 2, MaterialType: "HDPE", WeightKg: 9.0, CarbonReductionKg: 4.5, DataSource: model.DataSourceDemo}
	legacy := &model.RecyclingOrder{UserId: 3, MaterialType: "PP", WeightKg: 1.0, CarbonReductionKg: 0.5} // 空值 = 迁移前存量，按 REAL
	for _, o := range []*model.RecyclingOrder{real, demo, legacy} {
		require.NoError(t, repo.Create(o))
		require.NoError(t, repo.UpdateStatus(o.ID, "VERIFIED", nil))
	}

	weight, carbon, err := repo.SumVerified()
	require.NoError(t, err)
	// 只含 real(5.0) + legacy(1.0)；demo 的 9.0 被挡在外面
	require.InDelta(t, 6.0, weight, 0.01)
	require.InDelta(t, 3.0, carbon, 0.01)

	orders, exclKg, exclCarbon, err := repo.SumVerifiedExcluded()
	require.NoError(t, err)
	require.EqualValues(t, 1, orders)
	require.InDelta(t, 9.0, exclKg, 0.01)
	require.InDelta(t, 4.5, exclCarbon, 0.01)
}

// 月度窗口与序列同样只算真实订单，否则「本月北极星」会被造数顶上去。
func TestRecyclingOrder_MonthWindow_ExcludesNonRealSource(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)

	src := func(source string, weight float64) *model.RecyclingOrder {
		o := &model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: weight, DataSource: source}
		require.NoError(t, repo.Create(o))
		require.NoError(t, repo.UpdateStatus(o.ID, "VERIFIED", nil))
		return o
	}
	src(model.DataSourceReal, 2.0)
	src(model.DataSourceDemo, 20.0)

	start := time.Now().Add(-1 * time.Hour)
	end := time.Now().Add(1 * time.Hour)
	kg, err := repo.SumVerifiedInWindow(start, end)
	require.NoError(t, err)
	require.InDelta(t, 2.0, kg, 0.01)

	points, err := repo.ListVerifiedWeightSince(start)
	require.NoError(t, err)
	require.Len(t, points, 1)
	require.InDelta(t, 2.0, points[0].WeightKg, 0.01)
}
func TestRecyclingOrder_CountToday(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 1.0})

	count, err := repo.CountToday()
	require.NoError(t, err)
	require.Greater(t, count, int64(0))
}

func TestRecyclingOrder_CountByUser(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 1.0})
	repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "HDPE", WeightKg: 2.0})
	repo.Create(&model.RecyclingOrder{UserId: 2, MaterialType: "PP", WeightKg: 3.0})

	count, err := repo.CountByUser(1)
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
}

func TestRecyclingOrder_CountByUserAndStatus(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 1.0})
	repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "HDPE", WeightKg: 2.0})
	repo.UpdateStatus(1, "VERIFIED", nil)

	count, err := repo.CountByUserAndStatus(1, "VERIFIED")
	require.NoError(t, err)
	require.Equal(t, int64(1), count)
}

func TestRecyclingOrder_CountByDateRange(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 1.0})

	start := repo.db.NowFunc().Add(-24 * time.Hour)
	end := repo.db.NowFunc().Add(24 * time.Hour)

	count, err := repo.CountByDateRange(start, end)
	require.NoError(t, err)
	require.Equal(t, int64(1), count)
}

func TestRecyclingOrder_VerifiedCountByDateRange(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 1.0})
	repo.UpdateStatus(1, "VERIFIED", nil)

	start := repo.db.NowFunc().Add(-24 * time.Hour)
	end := repo.db.NowFunc().Add(24 * time.Hour)

	count, err := repo.VerifiedCountByDateRange(start, end)
	require.NoError(t, err)
	require.Equal(t, int64(1), count)
}

func TestRecyclingOrder_VerifiedWeightCarbonByDateRange(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 5.0, CarbonReductionKg: 2.5})
	repo.UpdateStatus(1, "VERIFIED", nil)

	start := repo.db.NowFunc().Add(-24 * time.Hour)
	end := repo.db.NowFunc().Add(24 * time.Hour)

	weight, carbon, err := repo.VerifiedWeightCarbonByDateRange(start, end)
	require.NoError(t, err)
	require.InDelta(t, 5.0, weight, 0.01)
	require.InDelta(t, 2.5, carbon, 0.01)
}

func TestRecyclingOrder_DistinctContributorsByDateRange(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 1.0})
	repo.Create(&model.RecyclingOrder{UserId: 2, MaterialType: "HDPE", WeightKg: 2.0})
	repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PP", WeightKg: 3.0})

	start := repo.db.NowFunc().Add(-24 * time.Hour)
	end := repo.db.NowFunc().Add(24 * time.Hour)

	count, err := repo.DistinctContributorsByDateRange(start, end)
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
}

func TestRecyclingOrder_ActivityByUsers(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 1.0})
	repo.Create(&model.RecyclingOrder{UserId: 2, MaterialType: "HDPE", WeightKg: 2.0})

	start := repo.db.NowFunc().Add(-24 * time.Hour)
	end := repo.db.NowFunc().Add(24 * time.Hour)

	activities, err := repo.ActivityByUsers([]uint64{1, 2}, start, end)
	require.NoError(t, err)
	require.Len(t, activities, 2)
}

func TestRecyclingOrder_ActivityByUsers_Empty(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)

	start := repo.db.NowFunc().Add(-24 * time.Hour)
	end := repo.db.NowFunc().Add(24 * time.Hour)

	activities, err := repo.ActivityByUsers([]uint64{}, start, end)
	require.NoError(t, err)
	require.Empty(t, activities)
}

func TestRecyclingOrder_UnattributedByDateRange(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	db.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 1.0, RecoveryPointID: 0, Status: "PENDING_VERIFY"})

	start := time.Now().Add(-24 * time.Hour)
	end := time.Now().Add(24 * time.Hour)
	buckets, err := repo.UnattributedByDateRange(start, end)
	require.NoError(t, err)
	require.Greater(t, len(buckets), 0)
}

func TestRecyclingOrder_UnattributedOrderIDs(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	db.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 1.0, RecoveryPointID: 0, Status: "PENDING_VERIFY"})

	start := time.Now().Add(-24 * time.Hour)
	end := time.Now().Add(24 * time.Hour)
	ids, err := repo.UnattributedOrderIDs(start, end, 10)
	require.NoError(t, err)
	require.Greater(t, len(ids), 0)
}

func TestRecyclingOrder_ListByDateRange(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	db.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 1.0})
	db.Create(&model.RecyclingOrder{UserId: 2, MaterialType: "HDPE", WeightKg: 2.0})

	start := time.Now().Add(-24 * time.Hour)
	end := time.Now().Add(24 * time.Hour)
	orders, total, err := repo.ListByDateRange(start, end, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Len(t, orders, 2)
}

// TestRecyclingOrder_SumVerifiedInWindow pins the north-star (月度循环塑料总重量)
// query semantics. Three things must hold, or the headline number lies:
//
//  1. only VERIFIED orders count — an unverified or rejected order is not yet
//     "circular plastic", and counting it makes the metric rise when people
//     submit junk;
//  2. the window is half-open [start, end) — an order landing exactly on the
//     first instant of next month must not be double-counted in both months;
//  3. windowing is by created_at (submission time), matching
//     VerifiedOrderStatsForUser, so a batch is never split across two months by
//     a late verification.
func TestRecyclingOrder_SumVerifiedInWindow(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)

	// create() stamps created_at = now, so each fixture gets its timestamp rewritten.
	seed := func(weight float64, createdAt time.Time, status string) {
		require.NoError(t, repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: weight}))
		var last model.RecyclingOrder
		require.NoError(t, db.Order("id DESC").First(&last).Error)
		require.NoError(t, db.Model(&model.RecyclingOrder{}).Where("id = ?", last.ID).
			Update("created_at", createdAt).Error)
		if status == "VERIFIED" {
			require.NoError(t, repo.UpdateStatus(last.ID, "VERIFIED", nil))
		}
	}

	dec1 := time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local)
	dec31 := time.Date(2026, 12, 31, 23, 30, 0, 0, time.Local)
	jan1 := time.Date(2027, 1, 1, 0, 0, 0, 0, time.Local) // 右边界：半开区间，必须落在窗外
	jan2 := time.Date(2027, 1, 2, 8, 0, 0, 0, time.Local)

	seed(5.0, dec1, "VERIFIED")          // 计入
	seed(3.0, dec31, "VERIFIED")         // 计入（月末 23:30 仍属本月）
	seed(7.0, jan2, "VERIFIED")          // 下月，不计入
	seed(100.0, dec1, "PENDING_VERIFY")  // 未核验，不计入
	seed(1000.0, jan1, "VERIFIED")       // 恰在右边界，不计入（防月份双计）

	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)
	end := time.Date(2027, 1, 1, 0, 0, 0, 0, time.Local)

	kg, err := repo.SumVerifiedInWindow(start, end)
	require.NoError(t, err)
	require.InDelta(t, 8.0, kg, 0.001)

	// 空窗口必须是 0 而不是报错或 NULL —— 新上线的月份一定是空的。
	empty, err := repo.SumVerifiedInWindow(
		time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local),
		time.Date(2026, 2, 1, 0, 0, 0, 0, time.Local))
	require.NoError(t, err)
	require.InDelta(t, 0.0, empty, 0.001)
}

// ===== 超时未核销自动关单 =====

func TestRecyclingOrder_ExpirePendingOlderThan(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	now := time.Now()

	// 1) 码过期很久 → 该被关
	stale := &model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 1, VerifyCode: "111111", VerifyCodeExpiresAt: now.Add(-3 * time.Hour), PendingPoints: 10}
	// 2) 刚过期 10 分钟 → 还在宽限期，不动（用户可能正在走过来）
	fresh := &model.RecyclingOrder{UserId: 2, MaterialType: "PET", WeightKg: 1, VerifyCode: "222222", VerifyCodeExpiresAt: now.Add(-10 * time.Minute), PendingPoints: 10}
	// 3) 已核验 → 无论多旧都不许碰
	verified := &model.RecyclingOrder{UserId: 3, MaterialType: "PET", WeightKg: 1, VerifyCode: "333333", VerifyCodeExpiresAt: now.Add(-5 * time.Hour), PendingPoints: 10}
	for _, o := range []*model.RecyclingOrder{stale, fresh, verified} {
		require.NoError(t, repo.Create(o))
	}
	require.NoError(t, db.Model(&model.RecyclingOrder{}).Where("id = ?", verified.ID).
		Updates(map[string]interface{}{"status": "VERIFIED"}).Error)

	closed, err := repo.ExpirePendingOlderThan(now.Add(-2 * time.Hour))
	require.NoError(t, err)
	require.Len(t, closed, 1)
	require.Equal(t, stale.ID, closed[0].ID)
	require.Equal(t, uint64(1), closed[0].UserId, "关单要带回 user_id，否则没法通知本人")

	var got model.RecyclingOrder
	require.NoError(t, db.First(&got, stale.ID).Error)
	require.Equal(t, "EXPIRED", got.Status)
	require.Contains(t, got.Notes, "超时未核销")

	var stillFresh model.RecyclingOrder
	require.NoError(t, db.First(&stillFresh, fresh.ID).Error)
	require.Equal(t, "PENDING_VERIFY", stillFresh.Status, "宽限期内的单不能被关")

	var stillVerified model.RecyclingOrder
	require.NoError(t, db.First(&stillVerified, verified.ID).Error)
	require.Equal(t, "VERIFIED", stillVerified.Status, "已核验的单永远是已核验")
}

func TestRecyclingOrder_ExpirePendingOlderThan_NothingDue(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	require.NoError(t, repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 1, VerifyCode: "555111", VerifyCodeExpiresAt: time.Now().Add(5 * time.Minute)}))

	closed, err := repo.ExpirePendingOlderThan(time.Now().Add(-2 * time.Hour))
	require.NoError(t, err)
	require.Empty(t, closed)
}

// ===== SP-8 反作弊风险结论落库与检索 =====

func TestRecyclingOrder_DefaultRiskIsClean(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	require.NoError(t, repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 2.0}))

	got, err := repo.FindByID(1)
	require.NoError(t, err)
	require.Equal(t, 0, got.RiskScore)
	require.Equal(t, "OK", got.RiskLevel)
	require.Empty(t, got.RiskFlags)
	require.Nil(t, got.RiskScannedAt)
}

func TestRecyclingOrder_UpdateFraudResult(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	require.NoError(t, repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 30.0}))

	require.NoError(t, repo.UpdateFraudResult(1, 60, "RISK", `["WEIGHT_OUTLIER"]`))

	got, err := repo.FindByID(1)
	require.NoError(t, err)
	require.Equal(t, 60, got.RiskScore)
	require.Equal(t, "RISK", got.RiskLevel)
	require.Equal(t, `["WEIGHT_OUTLIER"]`, got.RiskFlags)
	require.NotNil(t, got.RiskScannedAt)
}

func TestRecyclingOrder_ListRiskOrders(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)

	seed := func(score int, level, flags string) uint64 {
		require.NoError(t, repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 2.0}))
		var last model.RecyclingOrder
		require.NoError(t, db.Last(&last).Error)
		require.NoError(t, repo.UpdateFraudResult(last.ID, score, level, flags))
		return last.ID
	}

	okID := seed(0, "OK", "")
	riskID := seed(60, "RISK", `["WEIGHT_OUTLIER"]`)
	watchID := seed(20, "WATCH", `["LOW_AI_CONFIDENCE"]`)

	// 空 level：只返回非 OK，按风险分倒序 → RISK 在前，WATCH 在后。
	all, total, err := repo.ListRiskOrders("", 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Len(t, all, 2)
	require.Equal(t, riskID, all[0].ID)
	require.Equal(t, watchID, all[1].ID)

	// 指定 level：只返回 RISK。
	riskOnly, total, err := repo.ListRiskOrders("RISK", 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Equal(t, riskID, riskOnly[0].ID)

	// OK 单不进风险列表。
	for _, o := range all {
		require.NotEqual(t, okID, o.ID)
	}
}

func TestRecyclingOrder_CountRiskByLevel(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)

	seed := func(score int, level string) {
		require.NoError(t, repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 2.0}))
		var last model.RecyclingOrder
		require.NoError(t, db.Last(&last).Error)
		require.NoError(t, repo.UpdateFraudResult(last.ID, score, level, ""))
	}

	seed(0, "OK")
	seed(0, "OK")
	seed(20, "WATCH")
	seed(60, "RISK")

	counts, err := repo.CountRiskByLevel()
	require.NoError(t, err)
	require.Equal(t, int64(2), counts["OK"])
	require.Equal(t, int64(1), counts["WATCH"])
	require.Equal(t, int64(1), counts["RISK"])
}