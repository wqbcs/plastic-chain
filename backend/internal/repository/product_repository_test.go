package repository

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupProductDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Product{}))
	return db
}

func TestProduct_Create(t *testing.T) {
	db := setupProductDB(t)
	repo := NewProductRepository(db)

	p := &model.Product{UniqueCode: "PROD001", ProductName: "Test Product"}
	err := repo.Create(p)
	require.NoError(t, err)
	require.Greater(t, p.ID, uint64(0))
}

func TestProduct_FindByUniqueCode(t *testing.T) {
	db := setupProductDB(t)
	repo := NewProductRepository(db)

	db.Create(&model.Product{UniqueCode: "PROD001", ProductName: "Product A"})
	got, err := repo.FindByUniqueCode("PROD001")
	require.NoError(t, err)
	require.Equal(t, "Product A", got.ProductName)
}

func TestProduct_FindByUniqueCode_NotFound(t *testing.T) {
	db := setupProductDB(t)
	repo := NewProductRepository(db)

	_, err := repo.FindByUniqueCode("NOTEXIST")
	require.Equal(t, errcode.ErrNotFound, err)
}

func TestProduct_UpdateStatus(t *testing.T) {
	db := setupProductDB(t)
	repo := NewProductRepository(db)

	db.Create(&model.Product{UniqueCode: "PROD001", Status: "AVAILABLE"})
	err := repo.UpdateStatus(1, "SOLD")
	require.NoError(t, err)
}

func TestProduct_MarkAsExchanged(t *testing.T) {
	db := setupProductDB(t)
	repo := NewProductRepository(db)

	db.Create(&model.Product{UniqueCode: "PROD001", Status: "AVAILABLE"})
	err := repo.MarkAsExchanged(1, 100, 1)
	require.NoError(t, err)
}

func TestProduct_ListByStatus(t *testing.T) {
	db := setupProductDB(t)
	repo := NewProductRepository(db)

	db.Create(&model.Product{UniqueCode: "A", Status: "AVAILABLE"})
	db.Create(&model.Product{UniqueCode: "B", Status: "AVAILABLE"})
	db.Create(&model.Product{UniqueCode: "C", Status: "SOLD"})

	products, total, err := repo.ListByStatus("AVAILABLE", 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Len(t, products, 2)
}
