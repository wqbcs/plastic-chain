package repository

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/plastic-chain/backend/internal/model"
)

func newExchangeItemTestDB(t *testing.T) (*gorm.DB, *ExchangeItemRepository) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.ExchangeItem{}))
	return db, NewExchangeItemRepository(db)
}

// TestListActive_ExcludesSoldOutAndDerivesStockStatus 验收 M3 的两条契约：
// 1) 售罄商品不进 C 端列表；2) stock_status 由 stock_quantity 派生并随查询返回。
func TestListActive_ExcludesSoldOutAndDerivesStockStatus(t *testing.T) {
	db, repo := newExchangeItemTestDB(t)

	items := []model.ExchangeItem{
		{SpuID: 1, SkuID: 1, Name: "sold-out", RequiredPoints: 100, StockQuantity: 0, SupplyType: model.SupplyTypePartnerPickup, IsActive: true},
		{SpuID: 2, SkuID: 2, Name: "low", RequiredPoints: 100, StockQuantity: 5, SupplyType: model.SupplyTypePartnerPickup, IsActive: true},
		{SpuID: 3, SkuID: 3, Name: "sufficient", RequiredPoints: 100, StockQuantity: 20, SupplyType: model.SupplyTypeVirtual, IsActive: true},
	}
	require.NoError(t, db.Create(&items).Error)

	rows, total, err := repo.ListActive(1, 10, "")
	require.NoError(t, err)
	require.Equal(t, int64(2), total, "售罄商品不应计入 C 端总数")
	require.Len(t, rows, 2)

	byName := map[string]model.ExchangeItem{}
	for _, row := range rows {
		byName[row.Name] = row
	}
	require.Equal(t, model.StockStatusLow, byName["low"].StockStatus)
	require.Equal(t, model.StockStatusSufficient, byName["sufficient"].StockStatus)
	_, soldOut := byName["sold-out"]
	require.False(t, soldOut, "stock_quantity=0 的商品必须被过滤")

	detail, err := repo.FindByID(items[0].ID)
	require.NoError(t, err)
	require.Equal(t, model.StockStatusOutOfStock, detail.StockStatus) // 详情仍可按 id 查到
}
