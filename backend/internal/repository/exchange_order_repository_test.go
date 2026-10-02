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
