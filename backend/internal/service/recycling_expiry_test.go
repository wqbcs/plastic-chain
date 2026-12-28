package service

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// 超时关单是「没有结局的订单」唯一的出口：它必须真的改库、必须只关该关的、
// 而且通知器的缺失（比如后台任务在测试里没接实时推送）不能让它整批失败。
func TestExpireStalePendingOrders_ClosesAndCounts(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.RecyclingOrder{}))
	repo := repository.NewRecyclingOrderRepository(db)

	stale := &model.RecyclingOrder{UserId: 7, MaterialType: "PET", WeightKg: 1, VerifyCode: "984111", VerifyCodeExpiresAt: time.Now().Add(-4 * time.Hour)}
	keep := &model.RecyclingOrder{UserId: 8, MaterialType: "PET", WeightKg: 1, VerifyCode: "984222", VerifyCodeExpiresAt: time.Now().Add(5 * time.Minute)}
	require.NoError(t, repo.Create(stale))
	require.NoError(t, repo.Create(keep))

	n, err := ExpireStalePendingOrders(repo, nil, time.Now().Add(-2*time.Hour))
	require.NoError(t, err)
	require.Equal(t, 1, n)

	var got model.RecyclingOrder
	require.NoError(t, db.First(&got, stale.ID).Error)
	require.Equal(t, "EXPIRED", got.Status)

	var untouched model.RecyclingOrder
	require.NoError(t, db.First(&untouched, keep.ID).Error)
	require.Equal(t, "PENDING_VERIFY", untouched.Status)
}

func TestExpireStalePendingOrders_NoopWhenNothingDue(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.RecyclingOrder{}))
	repo := repository.NewRecyclingOrderRepository(db)

	n, err := ExpireStalePendingOrders(repo, nil, time.Now())
	require.NoError(t, err)
	require.Zero(t, n)
}
