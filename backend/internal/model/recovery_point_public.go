package model

import "time"

// RecoveryPointPublic 是 **C 端可见** 的回收点视图。
//
// 为什么需要这一层：此前 map_handler 与 mall_handler 直接把 model.RecoveryPoint
// 序列化给 C 端，于是 manager_user_id 与 contact_phone 跟着 JSON 一起出去了。
// contact_phone 是 M 端管理员登录的唯一凭据（AuthHandler.MLogin →
// FindByContactPhone），一旦某个点位按真实门店配置了核验员，任何一个登录用户
// 只要打开附近点位列表，就能拿到店长的登录手机号——而登录只需要「手机号 + 口令」
// 两个因子，等于把一个因子公开挂在墙上。当前库里 contact_phone 还全是空串，
// 所以这个泄漏还没有可见症状，这正是它危险的地方：等它有症状时已经是大面积扩散。
//
// 因此 C 端一律走这个 DTO，而不是「记得不要用 model.RecoveryPoint」这种口头约定：
// 敏感字段在类型层面就不存在，新增字段也不会自动穿透到 C 端。
//
// 另外补一个派生字段 VerifierReady：用户真正要问的是「这个点现在能不能核销」。
// 这个事实只能由后端从 binding 状态推出（contact_phone 非空 且 manager_user_id 非零），
// 让前端自己拼是在两个地方各写一遍同一条业务规则。注意它只表示「配了人」，
// 不表示「人此刻在岗」——真正的在岗判断发生在核销那一刻。
type RecoveryPointPublic struct {
	ID      uint64  `json:"id"`
	Name    string  `json:"name"`
	Address string  `json:"address"`
	Lat     float64 `json:"lat"`
	Lng     float64 `json:"lng"`

	OpeningHours     string  `json:"opening_hours"`
	Status           string  `json:"status"`
	CurrentStockKg   float64 `json:"current_stock_kg"`
	CapacityPerDayKg float64 `json:"capacity_per_day_kg"`
	QRCodeURL        string  `json:"qr_code_url"`

	ProvinceCode string `json:"province_code"`
	Province     string `json:"province"`
	City         string `json:"city"`
	SceneType    string `json:"scene_type"`
	UrbanRural   string `json:"urban_rural"`

	ServiceRadiusM    *int       `json:"service_radius_m"`
	AcceptedMaterials string     `json:"accepted_materials"`
	LastClearedAt     *time.Time `json:"last_cleared_at"`
	ClearedDaysAgo    *int       `json:"cleared_days_ago"`

	// VerifierReady：「这个点位现在有人能核销吗」。
	VerifierReady bool `json:"verifier_ready"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Public 把内部模型降级成 C 端视图，丢弃运营侧字段（负责人账号、联系手机号）。
func (p RecoveryPoint) Public() RecoveryPointPublic {
	return RecoveryPointPublic{
		ID:                p.ID,
		Name:              p.Name,
		Address:           p.Address,
		Lat:               p.Lat,
		Lng:               p.Lng,
		OpeningHours:      p.OpeningHours,
		Status:            p.Status,
		CurrentStockKg:    p.CurrentStockKg,
		CapacityPerDayKg:  p.CapacityPerDayKg,
		QRCodeURL:         p.QRCodeURL,
		ProvinceCode:      p.ProvinceCode,
		Province:          p.Province,
		City:              p.City,
		SceneType:         p.SceneType,
		UrbanRural:        p.UrbanRural,
		ServiceRadiusM:    p.ServiceRadiusM,
		AcceptedMaterials: p.AcceptedMaterials,
		LastClearedAt:     p.LastClearedAt,
		ClearedDaysAgo:    p.ClearedDaysAgo,
		VerifierReady:     p.HasVerifier(),
		CreatedAt:         p.CreatedAt,
		UpdatedAt:         p.UpdatedAt,
	}
}

// HasVerifier 判断该点位当前是否配齐了可登录的核验员。
//
// 判定口径与前端 utils/verifier.js 的 verifierStatus 保持一致（两边都读同一对字段）：
// 只有手机号、或只有账号，都不算配好——那是最难查的状态，界面看起来「配过了」，
// 实际登录不了。这里要求两个字段同时成立。
func (p RecoveryPoint) HasVerifier() bool {
	return p.ContactPhone != "" && p.ManagerUserID != 0
}
