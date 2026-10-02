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

	err := repo.RejectOrder("VC001", "质量不合格")
	require.NoError(t, err)

	got, _ := repo.FindByID(1)
	require.Equal(t, "REJECTED", got.Status)
	require.Equal(t, "质量不合格", got.Notes)
}

func TestRecyclingOrder_RejectOrder_NotFound(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)

	err := repo.RejectOrder("NONEXIST", "test")
	require.Error(t, err)
}

func TestRecyclingOrder_ListPendingByPoint(t *testing.T) {
	db := setupRecyclingDB(t)
	repo := NewRecyclingOrderRepository(db)
	db.Exec("ALTER TABLE recycling_orders ADD COLUMN recovery_point_id BIGINT UNSIGNED DEFAULT 0")
	repo.Create(&model.RecyclingOrder{UserId: 1, MaterialType: "PET", WeightKg: 1.0, RecoveryPointID: 10})
	repo.Create(&model.RecyclingOrder{UserId: 2, MaterialType: "HDPE", WeightKg: 2.0, RecoveryPointID: 10})

	orders, total, err := repo.ListPendingByPoint(10, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Len(t, orders, 2)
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
