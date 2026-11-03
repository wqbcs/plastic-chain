package repository

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupExchangeOrderDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(&model.ExchangeOrder{}))
	return db
}

func TestExchangeOrder_Create(t *testing.T) {
	db := setupExchangeOrderDB(t)
	repo := NewExchangeOrderRepository(db)

	order := &model.ExchangeOrder{UserID: 1, ItemID: 1, Quantity: 2, Status: "PENDING"}
	err := repo.Create(order)
	require.NoError(t, err)
	require.Greater(t, order.ID, uint64(0))
}

func TestExchangeOrder_FindByOrderNo(t *testing.T) {
	db := setupExchangeOrderDB(t)
	repo := NewExchangeOrderRepository(db)

	// Use repo.Create to get auto-generated order_no
	order := &model.ExchangeOrder{OrderNo: "ORD001", UserID: 1, ItemID: 1, Quantity: 1, Status: "PENDING"}
	err := repo.Create(order)
	require.NoError(t, err)

	got, err := repo.FindByOrderNo("ORD001")
	require.NoError(t, err)
	require.Equal(t, uint64(1), got.UserID)
}

func TestExchangeOrder_FindByOrderNo_NotFound(t *testing.T) {
	db := setupExchangeOrderDB(t)
	repo := NewExchangeOrderRepository(db)

	_, err := repo.FindByOrderNo("NOTEXIST")
	require.Equal(t, errcode.ErrNotFound, err)
}

func TestExchangeOrder_ListByUserID(t *testing.T) {
	db := setupExchangeOrderDB(t)
	repo := NewExchangeOrderRepository(db)

	// Create orders using repo.Create to get auto-generated order_no
	db.Create(&model.ExchangeOrder{OrderNo: "ORD001", UserID: 1, Status: "PENDING"})
	db.Create(&model.ExchangeOrder{OrderNo: "ORD002", UserID: 1, Status: "COMPLETED"})
	db.Create(&model.ExchangeOrder{OrderNo: "ORD003", UserID: 2, Status: "PENDING"})

	orders, total, err := repo.ListByUserID(1, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Len(t, orders, 2)
}

func TestExchangeOrder_UpdateStatus(t *testing.T) {
	db := setupExchangeOrderDB(t)
	repo := NewExchangeOrderRepository(db)

	// Create order via repo.Create to get auto-generated order_no
	order := &model.ExchangeOrder{UserID: 1, ItemID: 1, Quantity: 1, Status: "PENDING"}
	err := repo.Create(order)
	require.NoError(t, err)

	err = repo.UpdateStatus(order.ID, "COMPLETED", nil)
	require.NoError(t, err)
}

func TestExchangeOrder_ListAll(t *testing.T) {
	db := setupExchangeOrderDB(t)
	repo := NewExchangeOrderRepository(db)

	for i := 0; i < 5; i++ {
		db.Create(&model.ExchangeOrder{OrderNo: "ALL00" + string(rune('1'+i)), UserID: 1, Status: "PENDING"})
	}

	orders, total, err := repo.ListAll(1, 3)
	require.NoError(t, err)
	require.Equal(t, int64(5), total)
	require.Len(t, orders, 3)
}

func TestExchangeOrder_CountByStatus(t *testing.T) {
	db := setupExchangeOrderDB(t)
	repo := NewExchangeOrderRepository(db)

	db.Create(&model.ExchangeOrder{OrderNo: "P1", UserID: 1, Status: "PENDING"})
	db.Create(&model.ExchangeOrder{OrderNo: "P2", UserID: 1, Status: "PENDING"})
	db.Create(&model.ExchangeOrder{OrderNo: "C1", UserID: 1, Status: "COMPLETED"})

	count, err := repo.CountByStatus("PENDING")
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
}

func TestExchangeOrder_CountAll(t *testing.T) {
	db := setupExchangeOrderDB(t)
	repo := NewExchangeOrderRepository(db)

	db.Create(&model.ExchangeOrder{OrderNo: "CA1", UserID: 1, Status: "PENDING"})
	db.Create(&model.ExchangeOrder{OrderNo: "CA2", UserID: 1, Status: "COMPLETED"})

	count, err := repo.CountAll()
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
}

// ---------------------------------------------------------------------------
// CancelPendingForUser：状态闸门在 WHERE 里，0 行即失败（幂等与 IDOR 的唯一保证）
// ---------------------------------------------------------------------------

func TestExchangeOrder_CancelPendingForUser(t *testing.T) {
	db := setupExchangeOrderDB(t)
	repo := NewExchangeOrderRepository(db)

	order := &model.ExchangeOrder{UserID: 1, ItemID: 1, Quantity: 1, Status: "PENDING"}
	require.NoError(t, repo.Create(order))

	rows, err := repo.CancelPendingForUser(db, order.ID, 1)
	require.NoError(t, err)
	require.Equal(t, int64(1), rows)

	got, err := repo.FindByID(order.ID)
	require.NoError(t, err)
	require.Equal(t, "CANCELLED", got.Status)
}

// 归属不符：0 行，且订单状态不动 —— 这是跨账号 404 的底层事实。
func TestExchangeOrder_CancelPendingForUser_WrongUser(t *testing.T) {
	db := setupExchangeOrderDB(t)
	repo := NewExchangeOrderRepository(db)

	order := &model.ExchangeOrder{UserID: 1, ItemID: 1, Quantity: 1, Status: "PENDING"}
	require.NoError(t, repo.Create(order))

	rows, err := repo.CancelPendingForUser(db, order.ID, 2)
	require.NoError(t, err)
	require.Equal(t, int64(0), rows)

	got, err := repo.FindByID(order.ID)
	require.NoError(t, err)
	require.Equal(t, "PENDING", got.Status)
}

// 终态不符：重复取消 / 已 COMPLETED 都是 0 行 —— 这是 409 的底层事实。
func TestExchangeOrder_CancelPendingForUser_NotPending(t *testing.T) {
	db := setupExchangeOrderDB(t)
	repo := NewExchangeOrderRepository(db)

	order := &model.ExchangeOrder{UserID: 1, ItemID: 1, Quantity: 1, Status: "PENDING"}
	require.NoError(t, repo.Create(order))
	// repo.Create 会强制置为 PENDING（下单入口的唯一合法初始态），
	// 这里再直接改库模拟「已核销」的终态。
	require.NoError(t, db.Model(&model.ExchangeOrder{}).Where("id = ?", order.ID).
		Update("status", "COMPLETED").Error)

	rows, err := repo.CancelPendingForUser(db, order.ID, 1)
	require.NoError(t, err)
	require.Equal(t, int64(0), rows)
}
