package repository

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupExchangeItemDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(&model.ExchangeItem{}))
	return db
}

// helper to create item with raw SQL to ensure zero values are saved
func createItemRaw(db *gorm.DB, name string, isActive bool, categoryL2 string, spuid, skuid uint, stockQty int) {
	db.Exec("INSERT INTO exchange_items (name, description, is_active, category_l2, spu_id, sku_id, stock_quantity, category, required_points, created_at, updated_at) VALUES (?, '', ?, ?, ?, ?, ?, 'OFFICE', ?, ?, ?)",
		name, isActive, categoryL2, spuid, skuid, stockQty, 10, db.NowFunc(), db.NowFunc())
}

func TestExchangeItem_ListActive(t *testing.T) {
	db := setupExchangeItemDB(t)
	repo := NewExchangeItemRepository(db)

	createItemRaw(db, "Item1", true, "electronics", 1, 1, 10)
	createItemRaw(db, "Item2", true, "electronics", 2, 2, 20)
	createItemRaw(db, "Item3", false, "electronics", 3, 3, 30)

	items, total, err := repo.ListActive(1, 10, "electronics")
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Len(t, items, 2)
}

func TestExchangeItem_ListActive_WithCategory(t *testing.T) {
	db := setupExchangeItemDB(t)
	repo := NewExchangeItemRepository(db)

	createItemRaw(db, "A", true, "electronics", 1, 1, 10)
	createItemRaw(db, "B", true, "clothing", 2, 2, 20)

	items, total, err := repo.ListActive(1, 10, "clothing")
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, items, 1)
	require.Equal(t, "B", items[0].Name)
}

func TestExchangeItem_FindByID_Success(t *testing.T) {
	db := setupExchangeItemDB(t)
	repo := NewExchangeItemRepository(db)

	createItemRaw(db, "Item1", true, "", 1, 1, 10)
	got, err := repo.FindByID(1)
	require.NoError(t, err)
	require.Equal(t, "Item1", got.Name)
}

func TestExchangeItem_FindByID_NotFound(t *testing.T) {
	db := setupExchangeItemDB(t)
	repo := NewExchangeItemRepository(db)

	_, err := repo.FindByID(99999)
	require.Equal(t, errcode.ErrNotFound, err)
}

func TestExchangeItem_DecrementStock(t *testing.T) {
	db := setupExchangeItemDB(t)
	repo := NewExchangeItemRepository(db)

	createItemRaw(db, "Item1", true, "", 1, 1, 10)
	rows, err := repo.DecrementStock(db, 1, 3)
	require.NoError(t, err)
	require.Equal(t, int64(1), rows)

	got, _ := repo.FindByID(1)
	require.Equal(t, 7, got.StockQuantity)
}

func TestExchangeItem_DecrementStock_Insufficient(t *testing.T) {
	db := setupExchangeItemDB(t)
	repo := NewExchangeItemRepository(db)

	// Create item with stock=0
	createItemRaw(db, "Empty", true, "", 1, 1, 0)

	// 条件更新匹配 0 行时 GORM 的 Error 仍为 nil；必须靠 RowsAffected 判定失败，
	// 否则库存不足会被当成成功，形成静默超卖（D4）。
	rows, err := repo.DecrementStock(db, 1, 5)
	require.NoError(t, err)
	require.Equal(t, int64(0), rows)

	// Verify stock is still 0 (wasn't changed)
	got, _ := repo.FindByID(1)
	require.Equal(t, 0, got.StockQuantity)
}

func TestExchangeItem_ListAdmin(t *testing.T) {
	db := setupExchangeItemDB(t)
	repo := NewExchangeItemRepository(db)

	for i := 0; i < 5; i++ {
		createItemRaw(db, "Item"+string(rune('A'+i)), true, "", uint(i+1), uint(i+1), 10)
	}

	items, total, err := repo.ListAdmin(1, 3)
	require.NoError(t, err)
	require.Equal(t, int64(5), total)
	require.Len(t, items, 3)
}

func TestExchangeItem_Create(t *testing.T) {
	db := setupExchangeItemDB(t)
	repo := NewExchangeItemRepository(db)

	item := &model.ExchangeItem{Name: "NewItem", IsActive: true, StockQuantity: 100, SpuID: 1, SkuID: 1, Category: "OFFICE"}
	err := repo.Create(item)
	require.NoError(t, err)
	require.Greater(t, item.ID, uint64(0))
	require.False(t, item.CreatedAt.IsZero())
}

func TestExchangeItem_Update(t *testing.T) {
	db := setupExchangeItemDB(t)
	repo := NewExchangeItemRepository(db)

	createItemRaw(db, "Original", true, "", 1, 1, 10)
	err := repo.Update(1, map[string]interface{}{"stock_quantity": 50})
	require.NoError(t, err)

	got, _ := repo.FindByID(1)
	require.Equal(t, 50, got.StockQuantity)
}

func TestExchangeItem_Delete(t *testing.T) {
	db := setupExchangeItemDB(t)
	repo := NewExchangeItemRepository(db)

	createItemRaw(db, "ToDel", true, "", 1, 1, 10)
	err := repo.Delete(1)
	require.NoError(t, err) // Soft delete doesn't return error

	// Verify the item is now inactive (FindByID still finds it, but IsActive is false)
	got, err := repo.FindByID(1)
	require.NoError(t, err) // Item still exists, just inactive
	require.False(t, got.IsActive)
}

func TestExchangeItem_CountAll(t *testing.T) {
	db := setupExchangeItemDB(t)
	repo := NewExchangeItemRepository(db)

	createItemRaw(db, "A", true, "", 1, 1, 10)
	createItemRaw(db, "B", false, "", 2, 2, 20)
	createItemRaw(db, "C", true, "", 3, 3, 30)

	count, err := repo.CountAll()
	require.NoError(t, err)
	require.Equal(t, int64(3), count)
}
