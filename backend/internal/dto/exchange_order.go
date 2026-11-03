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
