package dto

import "time"

// ExchangeOrderView 是 C 端「我的兑换订单」列表的一行。
//
// 只增不改：ExchangeOrder 原有的 id/order_no/user_id/item_id/quantity/
// total_points/pickup_point_id/status/self_pickup_code/pickup_expiry_at/
// completed_at/created_at/updated_at 全部保留，额外附带商品与自提点的展示字段，
// 由仓储层一次 JOIN 预取（2 条固定查询：count + select），避免逐单查详情。
//
// points_spent 不单独提供：它恒等于 total_points（服务端计价 item.RequiredPoints *
// quantity），保留 total_points 即可，避免同一个数字出现两套字段名。
type ExchangeOrderView struct {
	ID             uint64     `gorm:"column:id" json:"id"`
	OrderNo        string     `gorm:"column:order_no" json:"order_no"`
	UserID         uint64     `gorm:"column:user_id" json:"user_id"`
	ItemID         uint64     `gorm:"column:item_id" json:"item_id"`
	Quantity       int        `gorm:"column:quantity" json:"quantity"`
	TotalPoints    int        `gorm:"column:total_points" json:"total_points"`
	PickupPointID  uint64     `gorm:"column:pickup_point_id" json:"pickup_point_id"`
	Status         string     `gorm:"column:status" json:"status"`
	SelfPickupCode string     `gorm:"column:self_pickup_code" json:"self_pickup_code"`
	PickupExpiryAt *time.Time `gorm:"column:pickup_expiry_at" json:"pickup_expiry_at"`
	CompletedAt    *time.Time `gorm:"column:completed_at" json:"completed_at"`
	CreatedAt      time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt      time.Time  `gorm:"column:updated_at" json:"updated_at"`

	ItemName        string `gorm:"column:item_name" json:"item_name"`
	ItemImageURL    string `gorm:"column:item_image_url" json:"item_image_url"`
	SupplyType      string `gorm:"column:supply_type" json:"supply_type"`
	PickupPointName string `gorm:"column:pickup_point_name" json:"pickup_point_name"`
}

// ExchangeOrderLabel 是后台兑换订单表需要的人读字段：谁换的、换了什么。
//
// 为什么单独一个类型而不是往 model.ExchangeOrder 上挂 json 字段：这两列只在
// 后台联表场景有值，挂进 model 会让 C 端 /mall/orders 的响应里凭空多出两个
// 永远为空的键，下游还得猜它为什么空。
type ExchangeOrderLabel struct {
	UserNickname string
	ItemName     string
}

// AdminExchangeOrderView 是后台兑换订单列表的一行。
//
// 原先前端直接渲染 user_id / item_id，运营看到的是「用户 68 / 商品 1」——
// 外键摊给运营看，还要自己跑去用户页、商品页对 ID。这里把昵称与商品名
// 一并带上，ID 仍然保留（用于追溯与联查）。
//
// 字段必须覆盖 model.ExchangeOrder 的全部 json 键（契约测试 assertDrift 会逐键比对）：
// 后台列表虽然不展示自提码/过期时间，但客服对单、核销排查都要用到它们，
// 少一个键就是悄悄把能力从接口上摘掉了。
type AdminExchangeOrderView struct {
	ID             uint64     `json:"id"`
	OrderNo        string     `json:"order_no"`
	UserID         uint64     `json:"user_id"`
	UserNickname   string     `json:"user_nickname"`
	ItemID         uint64     `json:"item_id"`
	ItemName       string     `json:"item_name"`
	Quantity       int        `json:"quantity"`
	TotalPoints    int        `json:"total_points"`
	PickupPointID  uint64     `json:"pickup_point_id"`
	Status         string     `json:"status"`
	SelfPickupCode string     `json:"self_pickup_code"`
	PickupExpiryAt *time.Time `json:"pickup_expiry_at"`
	CompletedAt    *time.Time `json:"completed_at"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}
