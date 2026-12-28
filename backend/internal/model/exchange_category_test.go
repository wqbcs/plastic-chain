package model_test

// 兑换商品分类词表的护栏。
//
// 存在意义：category / category_l2 是自由 varchar，后端一份词表都没有，
// 结果 C 端商品详情与后台商品列表都把 ART / KEYCHAIN 这类码直接印在界面上。
// 这里锁定「按码给中文名、未登记的码原样返回、绝不猜成别的品类」。

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/plastic-chain/backend/internal/model"
)

func TestCategoryLabelOf(t *testing.T) {
	cases := []struct {
		code string
		want string
		why  string
	}{
		{"ART", "文创周边", "库里真实用到的码"},
		{"OFFICE", "办公用品", "库里真实用到的码"},
		{"HOME", "家居生活", "库里真实用到的码"},
		{"LIMITED", "联名限定", "库里真实用到的码"},
		{"", "", "空码保持空，不能变成某个默认品类"},
		{"MYSTERY", "MYSTERY", "未登记码原样返回：界面上看到它就是提醒去补词表"},
	}
	for _, c := range cases {
		require.Equal(t, c.want, model.CategoryLabelOf(c.code), c.why)
	}
}

func TestCategoryL2LabelOf(t *testing.T) {
	cases := []struct {
		code string
		want string
	}{
		{"KEYCHAIN", "钥匙扣"},
		{"DESK", "桌面收纳"},
		{"KITCHEN", "厨房用具"},
		{"DRINKWARE", "饮具"},
		{"GARDEN", "园艺"},
		{"DIGITAL", "数字权益"},
		{"BAG", "包袋"},
		{"COASTER", "杯垫"},
		{"", ""},                       // 二级类目可以为空（商品 8 就是这样）
		{"NOT_A_CODE", "NOT_A_CODE"},   // 未登记不猜
	}
	for _, c := range cases {
		require.Equal(t, c.want, model.CategoryL2LabelOf(c.code), c.code)
	}
}

// TestAfterFindFillsCategoryLabels 锁住「走 hook 自动填」：
// 任何查询路径读出来的 ExchangeItem 都该带着中文名，不依赖每个 handler 记得填。
func TestAfterFindFillsCategoryLabels(t *testing.T) {
	item := &model.ExchangeItem{Category: "HOME", CategoryL2: "KITCHEN", StockQuantity: 5}
	require.NoError(t, item.AfterFind(nil))

	require.Equal(t, "家居生活", item.CategoryLabel)
	require.Equal(t, "厨房用具", item.CategoryL2Label)
	// 同一个 hook 里 StockStatus 仍要照旧派生，别为了加分类名把原职责弄丢
	require.Equal(t, model.DeriveStockStatus(5), item.StockStatus)
}
