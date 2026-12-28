package model

// 兑换商品的分类词表。
//
// 为什么需要它：`exchange_items.category` / `category_l2` 是 varchar 自由填写的码
// （ART / OFFICE / HOME / LIMITED，二级 KEYCHAIN / DESK / …），后端从来没有一份
// 受控词表。结果是两端都把原始大写码直接上屏——C 端商品详情写「ART / KEYCHAIN」，
// 后台商品管理列表也是「ART / DIGITAL」，运营和用户都在读代码。
//
// 这里把词表放后端而不是各前端各写一份：两套前端（C 端 JS、后台 TS）如果各建字典，
// 运营新增一个品类就要改两个仓库，迟早走散。放在 model 层，由 ExchangeItem 的
// AfterFind 统一填充 category_label / category_l2_label，任何查询路径都自动带上。
//
// 未知码不抛错、不猜：回落成原码本身。运营填了个新品类，界面上会看到那个码，
// 这正是提醒「去词表里补一条」的信号；而不会静默显示成某个错误的既有品类。

// ExchangeCategoryLabels 是一级分类码 → 中文名。
var ExchangeCategoryLabels = map[string]string{
	"ART":     "文创周边",
	"OFFICE":  "办公用品",
	"HOME":    "家居生活",
	"LIMITED": "联名限定",
}

// ExchangeCategoryL2Labels 是二级类目码 → 中文名。
var ExchangeCategoryL2Labels = map[string]string{
	"KEYCHAIN":  "钥匙扣",
	"DESK":      "桌面收纳",
	"KITCHEN":   "厨房用具",
	"DRINKWARE": "饮具",
	"GARDEN":    "园艺",
	"DIGITAL":   "数字权益",
	"BAG":       "包袋",
	"COASTER":   "杯垫",
}

// CategoryLabelOf 返回一级分类的中文名；未登记时原样返回码（空码返回空串）。
func CategoryLabelOf(code string) string {
	if label, ok := ExchangeCategoryLabels[code]; ok {
		return label
	}
	return code
}

// CategoryL2LabelOf 返回二级类目的中文名；未登记时原样返回码（空码返回空串）。
func CategoryL2LabelOf(code string) string {
	if label, ok := ExchangeCategoryL2Labels[code]; ok {
		return label
	}
	return code
}

// AfterFind 不在这里重复实现：ExchangeItem 已有一个 AfterFind（派生 StockStatus），
// 分类名的填充合并进了那一个（models.go），否则同包重复声明直接编译失败。
