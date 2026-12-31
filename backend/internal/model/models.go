// Package model defines the domain entities persisted by the PlastiChain
// backend. Every struct carries GORM column tags aligned with the schema in
// docs/database_design.md (V1.0). Keeping all entities in a single file keeps
// the package small and avoids cyclic import surprises across repository /
// service / handler layers.
package model

import (
	"time"

	"gorm.io/gorm"
)

// User is the C-end (WeChat mini-program) account.
type User struct {
	ID                 uint64  `gorm:"primaryKey;autoIncrement" json:"id"`
	OpenID             string  `gorm:"column:open_id;type:varchar(64);not null;uniqueIndex" json:"open_id"`
	SessionKey         string  `gorm:"column:session_key;type:varchar(128)" json:"-"`
	Nickname           string  `gorm:"column:nickname;type:varchar(64);not null;default:''" json:"nickname"`
	AvatarURL          string  `gorm:"column:avatar_url;type:varchar(255);not null;default:''" json:"avatar_url"`
	MobileEncrypted    string  `gorm:"column:mobile_encrypted;type:varchar(128)" json:"-"`
	Phone              string  `gorm:"column:phone;type:varchar(32)" json:"phone"`
	StudentIDEncrypted string  `gorm:"column:student_id_encrypted;type:varchar(64)" json:"-"`
	PasswordHash       string  `gorm:"column:password_hash;type:varchar(128)" json:"-"`
	CarbonLevel        string  `gorm:"column:carbon_level;type:varchar(16);not null;default:'BRONZE'" json:"carbon_level"`
	PointsBalance      int     `gorm:"column:points_balance;type:int;not null;default:0" json:"points_balance"`
	TotalRecycledKg    float64 `gorm:"column:total_recycled_kg;type:decimal(10,2);not null;default:0" json:"total_recycled_kg"`
	// TotalRecycledCount counts *verified* recycling orders. 徽章 recycle_10/100
	// 必须按次数判定：重量是「环保量」，次数才是「行为频次」，用 kg 判次数会
	// 让一个 10kg 大件顶替 10 次回收，徽章语义直接失真。
	TotalRecycledCount int `gorm:"column:total_recycled_count;type:int;not null;default:0" json:"total_recycled_count"`
	Status             string  `gorm:"column:status;type:varchar(16);not null;default:'ACTIVE'" json:"status"`
	InviteCode         string  `gorm:"column:invite_code;type:varchar(32);uniqueIndex" json:"invite_code"`
	// DataSource 区分真实注册 / 演示造数 / 自动化测试残留（REAL/DEMO/TEST，空值按 REAL）。
	// 必要性来自实拍：C 端排行榜整屏是「塑链用户-001」「塑链用户8866」同分并列 ——
	// 那 59 个账号全是巡检与单测用 demo: 前缀登录留下的，不标来源就只能靠 open_id
	// 前缀这种约定去猜，猜错一次就是把测试残留当真实用户展示。
	DataSource         string  `gorm:"column:data_source;type:varchar(8);not null;default:'REAL';index" json:"data_source"`
	// Role distinguishes ordinary C-end users from administrators. Empty for
	// C-end users; "admin" only for accounts that may use AdminLogin.
	Role string `gorm:"column:role;type:varchar(16);not null;default:''" json:"role"`
	// Onboarded flags that the user has completed the UX-1 new-user 3-step
	// guided onboarding. C-end clients skip the guide when this is true.
	Onboarded bool `gorm:"column:onboarded;type:boolean;default:false" json:"onboarded"`
	// StreakDays / StreakLastDate back the FE-8 continuous-recycle gamification
	// (UX-3 daily-first / streak badge). StreakLastDate is the server (UTC+8)
	// natural day of the last counted recycle, formatted "2006-01-02".
	StreakDays     int       `gorm:"column:streak_days;type:int;not null;default:0" json:"streak_days"`
	StreakLastDate *string   `gorm:"column:streak_last_date;type:varchar(10)" json:"streak_last_date"`
	CreatedAt      time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt      time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName pins the physical table name.
func (User) TableName() string { return "users" }

// GetRole returns the user's role, defaulting to empty (ordinary C-end user).
func (u *User) GetRole() string {
	if u.Role == "" {
		return "user"
	}
	return u.Role
}

// IsAdmin reports whether the account carries administrative privileges.
func (u *User) IsAdmin() bool { return u.Role == "admin" }

// CarbonAccount is the per-user cumulative carbon-reduction ledger.
type CarbonAccount struct {
	ID                     uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID                 uint64     `gorm:"column:user_id;type:bigint unsigned;not null;uniqueIndex" json:"user_id"`
	TotalRecycledKg        float64    `gorm:"column:total_recycled_kg;type:decimal(10,2);not null;default:0" json:"total_recycled_kg"`
	TotalCarbonReductionKg float64    `gorm:"column:total_carbon_reduction_kg;type:decimal(10,2);not null;default:0" json:"total_carbon_reduction_kg"`
	CyclesCompleted        int        `gorm:"column:cycles_completed;type:int;not null;default:0" json:"cycles_completed"`
	BadgeLevel             string     `gorm:"column:badge_level;type:varchar(16);not null;default:'BRONZE'" json:"badge_level"`
	LevelProgress          int        `gorm:"column:level_progress;type:int;not null;default:0" json:"level_progress"`
	LastActivityAt         *time.Time `gorm:"column:last_activity_at" json:"last_activity_at"`
	CreatedAt              time.Time  `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt              time.Time  `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

func (CarbonAccount) TableName() string { return "carbon_accounts" }

// PointsTransaction records every point delta for a user.
type PointsTransaction struct {
	ID           uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID       uint64    `gorm:"column:user_id;type:bigint unsigned;not null;index" json:"user_id"`
	Amount       int       `gorm:"column:amount;type:bigint;not null" json:"amount"`
	BalanceAfter int       `gorm:"column:balance_after;type:bigint;not null" json:"balance_after"`
	Type         string    `gorm:"column:type;type:varchar(16);not null" json:"type"` // EARN/SPEND/RETURN/ADJUST/VOID
	SourceType   string    `gorm:"column:source_type;type:varchar(32);not null" json:"source_type"`
	SourceID     string    `gorm:"column:source_id;type:varchar(64);not null;index" json:"source_id"`
	Description  string    `gorm:"column:description;type:varchar(255);not null;default:''" json:"description"`
	Status       string    `gorm:"column:status;type:varchar(16);not null;default:'AWAITING'" json:"status"`
	CreatedAt    time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
}

func (PointsTransaction) TableName() string { return "points_transactions" }

// RecyclingOrder is a single recycling submission.
type RecyclingOrder struct {
	ID                  uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	UserId              uint64     `gorm:"column:user_id;type:bigint unsigned;not null;index" json:"user_id"`
	RecoveryPointID     uint64     `gorm:"column:recovery_point_id;type:bigint unsigned;not null;index" json:"recovery_point_id"`
	MaterialType        string     `gorm:"column:material_type;type:varchar(16);not null" json:"material_type"`
	WeightKg            float64    `gorm:"column:weight_kg;type:decimal(6,2);not null" json:"weight_kg"`
	CarbonScore         float64    `gorm:"column:carbon_score;type:decimal(10,4);not null;default:0" json:"carbon_score"`
	InfluencePoints     float64    `gorm:"column:influence_points;type:decimal(10,4);not null;default:0" json:"influence_points"`
	PollutionLevel      string     `gorm:"column:pollution_level;type:varchar(16);not null;default:'CLEAN'" json:"pollution_level"`
	AIConfidence        *float64   `gorm:"column:ai_confidence;type:decimal(4,3)" json:"ai_confidence"`
	CarbonReductionKg   float64    `gorm:"column:carbon_reduction_kg;type:decimal(10,4);not null;default:0" json:"carbon_reduction_kg"`
	PendingPoints       int        `gorm:"column:pending_points;type:int;not null;default:0" json:"pending_points"`
	VerifyCode          string     `gorm:"column:verify_code;type:varchar(16);not null" json:"verify_code"`
	VerifyCodeExpiresAt time.Time  `gorm:"column:verify_code_expires_at;not null" json:"verify_code_expires_at"`
	Status              string     `gorm:"column:status;type:varchar(16);not null;default:'PENDING_VERIFY'" json:"status"`
	VerifiedAt          *time.Time `gorm:"column:verified_at" json:"verified_at"`
	VerifiedBy          *uint64    `gorm:"column:verified_by;type:bigint unsigned" json:"verified_by"`
	Notes               string     `gorm:"column:notes;type:varchar(255);default:''" json:"notes"`
	ImageURL            string     `gorm:"column:image_url;type:varchar(255)" json:"image_url"`

	// RejectReasonCode 结构化驳回理由码（FE-10）：与申诉理由码同一份四类枚举
	// MATERIAL_MISMATCH / WEIGHT_DIFF / NOT_OFFSITE / OTHER。notes 仍存自由文本，
	// 结构化码独立成列，便于后台按码聚合、C 端按本地语言映射文案。
	RejectReasonCode    string     `gorm:"column:reject_reason_code;type:varchar(24);default:'';index" json:"reject_reason_code"`

	// PointAttribution 记录 RecoveryPointID **是怎么来的**（S8 数据血缘）。
	//
	// 加这一列不是为了整洁，而是因为归属方式决定了这个数字能不能上答辩台：
	// 「客户端声称投在 A 点」和「A 点管理员亲手扫了码」是强度完全不同的两种证据，
	// 落库后却长得一模一样。区域覆盖矩阵（证据包第六页）整页建立在归属之上，
	// 评委问"你怎么知道这单在这个点"时，没有血缘就只能答"系统里就是这么记的"。
	//
	// 取值（证据强度递减）：
	//   VERIFIER — 由核销人反推。核销人是 M 端点位管理员，扫码即物理签收，最强；
	//   DISPATCH — 派单引擎按用户实时坐标选定，次强；
	//   DECLARED — 客户端声称，服务端已校验该点位存在，最弱；
	//   ""       — 未归属。如实留空，绝不填一个"看起来合理"的点位。
	//
	// 可空 varchar，对存量行与既有 AutoMigrate 向后兼容（沿用 S2 区划字段做法）。
	PointAttribution string `gorm:"column:point_attribution;type:varchar(16);index" json:"point_attribution"`

	// DataSource 标明这单是真实业务，还是演示/测试造出来的数据。
	//
	// 为什么要单独一列，而不是继续用 notes：notes 是业务备注，会被系统覆盖。
	// 实测证据（2026-12-27 库）：18 单超时订单的 notes 全被超时任务改写成
	// 「超时未核销，系统自动关闭」，原本的 demo-seed 标记被冲得一个不剩，
	// 于是「这 18 单能不能算平台流失」在数据库里再也查不出来。
	// 一个会被业务写入覆盖的字段，不能承担「这个数字能不能上答辩台」的判定。
	//
	// 取值：REAL（真实）/ DEMO（演示造数）/ TEST（自动化测试）。
	// 默认 REAL 是刻意的：宁可漏标，不可把真实订单误标成演示而被人「合理地」忽略。
	DataSource string `gorm:"column:data_source;type:varchar(8);not null;default:'REAL';index" json:"data_source"`

	// 反作弊扫描结论（SP-8）。由 service 层调用纯函数扫描器 ScanOrderFraud 产出后落库：
	// RiskScore 0–100，RiskLevel OK/WATCH/RISK，RiskFlags 为规则码 JSON 数组文本，
	// RiskScannedAt 记录最近一次扫描时间。未扫描的存量行 RiskScore=0、RiskLevel=OK。
	// 独立成列而不是塞进 notes：notes 会被业务写入覆盖，不能承担可信度判定（同 data_source 同理）。
	RiskScore       int        `gorm:"column:risk_score;type:int;not null;default:0;index" json:"risk_score"`
	RiskLevel       string     `gorm:"column:risk_level;type:varchar(16);not null;default:'OK';index" json:"risk_level"`
	RiskFlags       string     `gorm:"column:risk_flags;type:varchar(512);default:''" json:"risk_flags"`
	RiskScannedAt   *time.Time `gorm:"column:risk_scanned_at" json:"risk_scanned_at"`

	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// 归属来源常量（S8）。刻意用显式字符串而非布尔/枚举整数：这几个值会直接出现在
// 举证数据包与对账表里，答辩现场读到 "VERIFIER" 能立刻懂，读到 2 不能。
const (
	// AttributionVerifier — 核销人反推，物理签收，最强证据。
	AttributionVerifier = "VERIFIER"
	// AttributionDispatch — 派单引擎按用户实时坐标选定。
	AttributionDispatch = "DISPATCH"
	// AttributionDeclared — 客户端声称且经服务端存在性校验。
	AttributionDeclared = "DECLARED"
)

// 数据来源常量。与归属来源同理用显式字符串：这些值会出现在看板文案与对账表里。
const (
	// DataSourceReal — 真实业务产生，默认值。
	DataSourceReal = "REAL"
	// DataSourceDemo — 演示/种子造数（cmd/seeddemo、手工 SQL 补数）。
	DataSourceDemo = "DEMO"
	// DataSourceTest — 自动化测试写入。
	DataSourceTest = "TEST"
)

// IsRealSource 判断这单能否计入对外口径（空值按 REAL 处理：存量行迁移前都是真实单）。
func (o RecyclingOrder) IsRealSource() bool {
	return o.DataSource == "" || o.DataSource == DataSourceReal
}

func (RecyclingOrder) TableName() string { return "recycling_orders" }

// RecyclingOrderCreateRequest is the payload accepted by the recycling submit
// endpoint. Only the fields strictly needed to open an order are required;
// recovery point / pollution defaults are applied server-side.
//
// OriginLat / OriginLng (R12 FE-4) carry the user's GPS so the dispatch service
// can recommend the nearest capacity-available recovery point. They are
// optional: when omitted the legacy manual recovery_point_id path is used.
type RecyclingOrderCreateRequest struct {
	MaterialType    string  `json:"material_type" binding:"required"`
	WeightKg        float64 `json:"weight_kg" binding:"required,gt=0"`
	RecoveryPointID uint64  `json:"recovery_point_id"`
	PollutionLevel  string  `json:"pollution_level"`
	ImageBase64     string  `json:"image_base64"`
	OriginLat       float64 `json:"origin_lat"`
	OriginLng       float64 `json:"origin_lng"`
}

// InviteRelation links an invitee to the inviter who referred them.
type InviteRelation struct {
	ID           uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	InviterID    uint64    `gorm:"column:inviter_id;type:bigint unsigned;not null;index" json:"inviter_id"`
	InviteeID    uint64    `gorm:"column:invitee_id;type:bigint unsigned;not null;uniqueIndex" json:"invitee_id"`
	Status       string    `gorm:"column:status;type:varchar(16);not null;default:'PENDING'" json:"status"` // PENDING/REWARDED
	RewardPoints int       `gorm:"column:reward_points;type:int;not null;default:0" json:"reward_points"`
	InviteCode   string    `gorm:"column:invite_code;type:varchar(32)" json:"invite_code"`
	CreatedAt    time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt    time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

func (InviteRelation) TableName() string { return "invite_relations" }

// Challenge is a time-bounded recycling goal users can participate in.
type Challenge struct {
	ID           uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	Title        string    `gorm:"column:title;type:varchar(128);not null" json:"title"`
	Description  string    `gorm:"column:description;type:varchar(512)" json:"description"`
	Metric       string    `gorm:"column:metric;type:varchar(16);not null;default:'points'" json:"metric"` // points/carbon
	Target       float64   `gorm:"column:target;type:decimal(12,2);not null" json:"target"`
	RewardPoints int       `gorm:"column:reward_points;type:int;not null;default:0" json:"reward_points"`
	StartAt      time.Time `gorm:"column:start_at;not null" json:"start_at"`
	EndAt        time.Time `gorm:"column:end_at;not null" json:"end_at"`
	Status       string    `gorm:"column:status;type:varchar(16);not null;default:'ACTIVE'" json:"status"` // ACTIVE/ENDED
	CreatedAt    time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt    time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

func (Challenge) TableName() string { return "challenges" }

// RecoveryPoint is a physical collection station.
type RecoveryPoint struct {
	ID            uint64  `gorm:"primaryKey;autoIncrement" json:"id"`
	Name          string  `gorm:"column:name;type:varchar(100);not null" json:"name"`
	Address       string  `gorm:"column:address;type:varchar(255);not null" json:"address"`
	Lat           float64 `gorm:"column:lat;type:decimal(10,7);not null" json:"lat"`
	Lng           float64 `gorm:"column:lng;type:decimal(10,7);not null" json:"lng"`
	ManagerUserID uint64  `gorm:"column:manager_user_id;type:bigint unsigned;not null" json:"manager_user_id"`
	// ContactPhone 是 M 端管理员登录的唯一凭据（AuthHandler.MLogin →
	// RecoveryPointRepository.FindByContactPhone）。R8/R9 架构文档一直把它列为
	// recovery_points 的字段，但建表与模型此前都漏了，导致生产上管理员无法登录。
	// 明文存储与现有登录查询一致；如果要加密，需同时改查询与密钥管理，属于另一件事。
	ContactPhone     string  `gorm:"column:contact_phone;type:varchar(32);index" json:"contact_phone"`
	OpeningHours     string  `gorm:"column:opening_hours;type:varchar(50);default:'08:00-20:00'" json:"opening_hours"`
	Status           string  `gorm:"column:status;type:varchar(16);not null;default:'ACTIVE'" json:"status"`
	CurrentStockKg   float64 `gorm:"column:current_stock_kg;type:decimal(10,2);not null;default:0" json:"current_stock_kg"`
	CapacityPerDayKg float64 `gorm:"column:capacity_per_day_kg;type:decimal(6,2);default:100" json:"capacity_per_day_kg"`
	QRCodeURL        string  `gorm:"column:qr_code_url;type:varchar(255)" json:"qr_code_url"`

	// DataSource 与 recycling_orders 同款：区分真实点位与演示/测试点位。
	// 为什么点位也要分：实拍发现 C 端排行榜上出现「[演示] 校园东门回收点 22.7 kg」，
	// 普通用户会把它当成真的网点。名字里带 [演示] 只是碰巧诚实，
	// 不能让口径依赖命名巧合 —— 名字随时会被运营改掉。
	DataSource string `gorm:"column:data_source;type:varchar(8);not null;default:'REAL';index" json:"data_source"`

	// —— 区域覆盖矩阵维度（S2 红旅·实效性）——
	// 结构化行政区划是**单一真源**。留空时由 pkg/region 从 Address 兜底解析；
	// 解析不出即如实计入"未识别"，绝不臆测填充。所有字段可空，保证对存量数据
	// 与既有 AutoMigrate 完全向后兼容。
	ProvinceCode string `gorm:"column:province_code;type:varchar(8);index" json:"province_code"`
	Province     string `gorm:"column:province;type:varchar(32);index" json:"province"`
	City         string `gorm:"column:city;type:varchar(32);index" json:"city"`
	SceneType    string `gorm:"column:scene_type;type:varchar(16);index" json:"scene_type"`   // 校园/社区/园区/商圈/其他
	UrbanRural   string `gorm:"column:urban_rural;type:varchar(16);index" json:"urban_rural"` // 城区/县域/乡镇

	// ServiceRadiusM 是「步行 15 分钟服务半径」（米），供地图叠加服务圈图层。
	//
	// 来源：高德千舆对三个示例点位做的 15 分钟步行等时圈实测（按真实路网批量
	// 测距），返回的是覆盖面积——兰工坪东门 1.14 km²、彭家坪东门 1.83 km²、
	// 兰州西站 0.91 km²。等时圈边界顶点属付费字段，因此这里落库的是**等面积圆
	// 半径** r=√(A/π)（602 / 763 / 538 米），用于可视化近似，不能反过来当精确
	// 可达性判定用（真实边界不规则，站场与快速路会把西站的圈切掉一角）。
	//
	// 为 nil 表示该点位没做过测算——前端不画圈，绝不用默认值凑一个圆出来。
	ServiceRadiusM *int `gorm:"column:service_radius_m" json:"service_radius_m"`

	// —— R14 FE-9「实时可交投能力」——
	//
	// AcceptedMaterials 是该点位实际接收的材质，逗号分隔的大写编码（PET,HDPE,PP）。
	// 为什么不用 JSON 列：管理端是人工补录，逗号串改起来最快，C 端 split 一次即可；
	// 空串表示「未登记」——前端不显示这一行，不假设「什么都能收」。
	AcceptedMaterials string `gorm:"column:accepted_materials;type:varchar(128)" json:"accepted_materials"`
	// LastClearedAt 是最近一次清运时间。它回答的是用户真正的顾虑：
	// 「这个点是不是已经堆满了」——库存数字是猜的，清运时间是可核的。
	// 为 nil 表示从未清运或未登记，前端不猜「N 天前」。
	LastClearedAt *time.Time `gorm:"column:last_cleared_at;type:datetime" json:"last_cleared_at"`
	// ClearedDaysAgo 是「距上次清运多少天」，由 Go 侧按 now 现算后填进来
	// （不落库、不走 SQL 的 DATEDIFF，避免数据库方言差异与时钟漂移）。
	ClearedDaysAgo *int `gorm:"-" json:"cleared_days_ago"`

	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

func (RecoveryPoint) TableName() string { return "recovery_points" }

// IsRealSource 判断点位能否出现在面向用户的列表里。
// 空值按 REAL：迁移前的点位都是真实点位，宁可多展示也不误藏真实网点。
func (p RecoveryPoint) IsRealSource() bool {
	return p.DataSource == "" || p.DataSource == DataSourceReal
}

// Product is a finished recycled good with a unique trace code.
type Product struct {
	ID                uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	UniqueCode        string    `gorm:"column:unique_code;type:varchar(20);not null;uniqueIndex" json:"unique_code"`
	ProductionBatchID uint64    `gorm:"column:production_batch_id;type:bigint unsigned;not null;index" json:"production_batch_id"`
	ParentProductID   *uint64   `gorm:"column:parent_product_id;type:bigint unsigned;index" json:"parent_product_id"`
	MaterialType      string    `gorm:"column:material_type;type:varchar(16);not null" json:"material_type"`
	ProductName       string    `gorm:"column:product_name;type:varchar(100);not null" json:"product_name"`
	ProductType       string    `gorm:"column:product_type;type:varchar(50)" json:"product_type"`
	WeightKg          float64   `gorm:"column:weight_kg;type:decimal(6,2);not null" json:"weight_kg"`
	CarbonReductionKg float64   `gorm:"column:carbon_reduction_kg;type:decimal(10,4);not null" json:"carbon_reduction_kg"`
	CyclesCompleted   int       `gorm:"column:cycles_completed;type:int;not null;default:1" json:"cycles_completed"`
	QRCodeURL         string    `gorm:"column:qr_code_url;type:varchar(255)" json:"qr_code_url"`
	Status            string    `gorm:"column:status;type:varchar(16);not null;default:'AVAILABLE'" json:"status"`
	ExchangeOrderID   *uint64   `gorm:"column:exchange_order_id;type:bigint unsigned;index" json:"exchange_order_id"`
	OwnerUserID       *uint64   `gorm:"column:owner_user_id;type:bigint unsigned;index" json:"owner_user_id"`
	CreatedAt         time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt         time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

func (Product) TableName() string { return "products" }

// ExchangeItem is a points-mall item.
//
// SupplyType 显式声明「这件商品由谁供给」，而不是让库存数字自己说话：
//   - SELF_OP       自营实物（需采购/成本台账，本阶段禁止上架）；
//   - PARTNER_PICKUP 合作点位寄售（实物，履约在合作点位）；
//   - VIRTUAL       虚拟权益（无实物成本）。
//
// StockStatus 不落库，由 StockQuantity 派生后随响应返回，避免前端/后端
// 各自猜「库存低」的阈值而出现两套口径。
type ExchangeItem struct {
	ID             uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	SpuID          uint      `gorm:"column:spu_id;type:int unsigned;not null" json:"spu_id"`
	SkuID          uint      `gorm:"column:sku_id;type:int unsigned;not null" json:"sku_id"`
	Name           string    `gorm:"column:name;type:varchar(100);not null" json:"name"`
	Description    string    `gorm:"column:description;type:text;not null" json:"description"`
	ImageURL       string    `gorm:"column:image_url;type:varchar(255)" json:"image_url"`
	Material       string    `gorm:"column:material;type:varchar(100);default:'95%回收塑料+5%硅胶'" json:"material"`
	RequiredPoints int       `gorm:"column:required_points;type:int;not null" json:"required_points"`
	StockQuantity  int       `gorm:"column:stock_quantity;type:int;not null;default:0" json:"stock_quantity"`
	SupplyType     string    `gorm:"column:supply_type;type:varchar(16);not null;default:'PARTNER_PICKUP'" json:"supply_type"`
	StockStatus    string    `gorm:"-" json:"stock_status"`
	MinPoints      *int      `gorm:"column:min_points;type:int" json:"min_points"`
	MaxPoints      *int      `gorm:"column:max_points;type:int" json:"max_points"`
	IsActive       bool      `gorm:"column:is_active;type:boolean;default:true" json:"is_active"`
	SortOrder      int       `gorm:"column:sort_order;type:int;default:0" json:"sort_order"`
	Category       string    `gorm:"column:category;type:varchar(16);default:'OFFICE'" json:"category"`
	CategoryL2     string    `gorm:"column:category_l2;type:varchar(32);default:''" json:"category_l2"` // 二级类目（CO-2 文创扩展）
	// CategoryLabel / CategoryL2Label 是给界面用的中文名，由 AfterFind 按
	// exchange_category.go 的词表填充。不落库（gorm:"-"）：码是真相，名是展示。
	CategoryLabel   string `gorm:"-" json:"category_label"`
	CategoryL2Label string `gorm:"-" json:"category_l2_label"`
	// DataSource 记录这件商品是不是造数（REAL/DEMO/TEST，空值按 REAL）。
	// 商品名是运营文案，不能拿来当来源标记 —— 名字里写「[演示]」只是当下凑巧诚实，
	// 运营改一次名字，演示商品就变成"真实在售"。C 端据此打「示例」角标。
	DataSource     string    `gorm:"column:data_source;type:varchar(8);not null;default:'REAL';index" json:"data_source"`
	CreatedAt      time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt      time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

func (ExchangeItem) TableName() string { return "exchange_items" }

// SupplyType 取值。SELF_OP 是合法枚举，但在采购/成本台账落地前禁止创建。
const (
	SupplyTypeSelfOp        = "SELF_OP"
	SupplyTypePartnerPickup = "PARTNER_PICKUP"
	SupplyTypeVirtual       = "VIRTUAL"
)

// StockStatus 取值，与 docs/api_spec.md §6.3 一致。
const (
	StockStatusSufficient = "sufficient"
	StockStatusLow        = "low"
	StockStatusOutOfStock = "out_of_stock"
)

// LowStockThreshold 是「低库存」的上界（含）：>10 充足，1-10 紧张，0 售罄。
const LowStockThreshold = 10

// DeriveStockStatus 是库存状态的唯一口径来源。
func DeriveStockStatus(stockQuantity int) string {
	switch {
	case stockQuantity <= 0:
		return StockStatusOutOfStock
	case stockQuantity <= LowStockThreshold:
		return StockStatusLow
	default:
		return StockStatusSufficient
	}
}

// AfterFind 在每次查询后派生 StockStatus 与分类中文名，保证所有读路径（C 端列表/
// 详情、admin 列表）都返回同一个口径；写入路径由 handler 显式赋值。
func (i *ExchangeItem) AfterFind(tx *gorm.DB) error {
	i.StockStatus = DeriveStockStatus(i.StockQuantity)
	// 分类码 → 中文名同在此处派生：后端从来没有分类词表，前端只能把
	// ART / KEYCHAIN 这类原始码直接上屏。词表见 exchange_category.go。
	i.CategoryLabel = CategoryLabelOf(i.Category)
	i.CategoryL2Label = CategoryL2LabelOf(i.CategoryL2)
	return nil
}

// ExchangeOrder is a points-mall redemption order.
type ExchangeOrder struct {
	ID             uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	OrderNo        string     `gorm:"column:order_no;type:varchar(32);not null;uniqueIndex" json:"order_no"`
	UserID         uint64     `gorm:"column:user_id;type:bigint unsigned;not null;index" json:"user_id"`
	ItemID         uint64     `gorm:"column:item_id;type:bigint unsigned;not null;index" json:"item_id"`
	Quantity       int        `gorm:"column:quantity;type:int;not null;default:1" json:"quantity"`
	TotalPoints    int        `gorm:"column:total_points;type:int;not null;default:0" json:"total_points"`
	PickupPointID  uint64     `gorm:"column:pickup_point_id;type:bigint unsigned;not null;index" json:"pickup_point_id"`
	Status         string     `gorm:"column:status;type:varchar(16);not null;default:'PENDING'" json:"status"`
	SelfPickupCode string     `gorm:"column:self_pickup_code;type:varchar(16);not null" json:"self_pickup_code"`
	PickupExpiryAt *time.Time `gorm:"column:pickup_expiry_at" json:"pickup_expiry_at"`
	CompletedAt    *time.Time `gorm:"column:completed_at" json:"completed_at"`
	CreatedAt      time.Time  `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt      time.Time  `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

func (ExchangeOrder) TableName() string { return "exchange_orders" }

// ReturnOrder records a user returning a product for re-cycling.
type ReturnOrder struct {
	ID               uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	OrderNo          string     `gorm:"column:order_no;type:varchar(32);not null;uniqueIndex" json:"order_no"`
	UserID           uint64     `gorm:"column:user_id;type:bigint unsigned;not null;index" json:"user_id"`
	ProductID        uint64     `gorm:"column:product_id;type:bigint unsigned;not null;index" json:"product_id"`
	Reason           string     `gorm:"column:reason;type:varchar(255);not null" json:"reason"`
	ReturnPoints     int        `gorm:"column:return_points;type:int;not null" json:"return_points"`
	Status           string     `gorm:"column:status;type:varchar(16);not null;default:'APPLIED'" json:"status"`
	VerificationCode string     `gorm:"column:verification_code;type:varchar(16);not null" json:"verification_code"`
	VerifiedAt       *time.Time `gorm:"column:verified_at" json:"verified_at"`
	VerifiedBy       *uint64    `gorm:"column:verified_by;type:bigint unsigned" json:"verified_by"`
	RejectionReason  string     `gorm:"column:rejection_reason;type:varchar(255);default:''" json:"rejection_reason"`
	CreatedAt        time.Time  `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt        time.Time  `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

func (ReturnOrder) TableName() string { return "return_orders" }

// SourceRecord is a single step in a product's provenance chain.
type SourceRecord struct {
	ID          uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	ProductID   uint64    `gorm:"column:product_id;type:bigint unsigned;not null;index" json:"product_id"`
	Stage       string    `gorm:"column:stage;type:varchar(32);not null" json:"stage"`
	StageData   string    `gorm:"column:stage_data;type:json;not null" json:"stage_data"`
	Operator    string    `gorm:"column:operator;type:varchar(100);default:'SYSTEM'" json:"operator"`
	ChainTxHash string    `gorm:"column:chain_tx_hash;type:varchar(66)" json:"chain_tx_hash"`
	Verified    bool      `gorm:"column:verified;type:boolean;default:false" json:"verified"`
	CreatedAt   time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
}

func (SourceRecord) TableName() string { return "source_records" }

// SysConfig is a typed key/value setting row.
type SysConfig struct {
	ID          uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	ConfigKey   string    `gorm:"column:config_key;type:varchar(100);not null;uniqueIndex" json:"config_key"`
	ConfigValue string    `gorm:"column:config_value;type:text;not null" json:"config_value"`
	ConfigType  string    `gorm:"column:config_type;type:varchar(16);not null;default:'STRING'" json:"config_type"`
	Description string    `gorm:"column:description;type:varchar(255);default:''" json:"description"`
	UpdatedBy   *uint64   `gorm:"column:updated_by;type:bigint unsigned" json:"updated_by"`
	UpdatedAt   time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

func (SysConfig) TableName() string { return "sys_configs" }

// CarbonCoefficient holds per-material emission/reduction factors.
type CarbonCoefficient struct {
	ID                      uint64  `gorm:"primaryKey;autoIncrement" json:"id"`
	MaterialType            string  `gorm:"column:material_type;type:varchar(16);not null;uniqueIndex" json:"material_type"`
	RecycleReductionFactor  float64 `gorm:"column:recycle_reduction_factor;type:decimal(6,4);not null;default:2.52" json:"recycle_reduction_factor"`
	TransportEmissionFactor float64 `gorm:"column:transport_emission_factor;type:decimal(6,4);not null;default:0.1" json:"transport_emission_factor"`
	ProcessingEnergyFactor  float64 `gorm:"column:processing_energy_factor;type:decimal(6,4);not null;default:0.05" json:"processing_energy_factor"`
	GridElectricityEmission float64 `gorm:"column:grid_electricity_emission;type:decimal(6,4);not null;default:0.5835" json:"grid_electricity_emission"`
	// FactorUnit is the human-readable unit for the primary factor (CO-5 disclosure).
	FactorUnit    string     `gorm:"column:factor_unit;type:varchar(32);not null;default:'kgCO₂e/kg'" json:"factor_unit"`
	// IsActive gates whether a coefficient participates in the public methodology
	// endpoint. Declared WITHOUT a `default` tag on purpose: GORM skips zero-value
	// fields that carry a default, which silently coerced is_active=false back to
	// true on insert — making deactivation impossible. Callers must set it
	// explicitly (the codebase always does: active=true, inactive=false).
	IsActive      bool       `gorm:"column:is_active;type:boolean" json:"is_active"`
	EffectiveFrom time.Time  `gorm:"column:effective_from;type:date;not null;default:'2025-01-01'" json:"effective_from"`
	EffectiveTo   *time.Time `gorm:"column:effective_to;type:date" json:"effective_to"`
	// Source is the provenance of the factor (BUILTIN / TIANGONG / IPCC / ...).
	// Existing rows default to BUILTIN; see R12 CO-4.
	Source string `gorm:"column:source;type:varchar(16);not null;default:'BUILTIN'" json:"source"`
	// SourceName is a human-readable label for the source (CO-5 disclosure).
	SourceName      string `gorm:"column:source_name;type:varchar(100);not null;default:''" json:"source_name"`
	StandardVersion string `gorm:"column:standard_version;type:varchar(32);default:''" json:"standard_version"`
	SourceURL       string `gorm:"column:source_url;type:varchar(255);default:''" json:"source_url"`
	// Boundary describes the scope boundaries of this factor (CO-5).
	Boundary string `gorm:"column:boundary;type:text;not null" json:"boundary"`
	// UncertaintyNote is the uncertainty range or confidence statement (CO-5).
	UncertaintyNote string    `gorm:"column:uncertainty_note;type:varchar(255);not null;default:''" json:"uncertainty_note"`
	CreatedAt       time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt       time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

func (CarbonCoefficient) TableName() string { return "carbon_coefficients" }

// RefreshToken stores only the SHA-256 hash of an issued refresh token.
type RefreshToken struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID    uint64    `gorm:"column:user_id;type:bigint unsigned;not null;index" json:"user_id"`
	TokenHash string    `gorm:"column:token_hash;type:varchar(64);not null;uniqueIndex" json:"-"`
	ExpiresAt time.Time `gorm:"column:expires_at;not null" json:"expires_at"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
}

func (RefreshToken) TableName() string { return "refresh_tokens" }

// RegisterRequest is the unified registration/login payload understood by
// AuthService.Register (used by both C-end and admin bootstrap paths).
type RegisterRequest struct {
	OpenID     string `json:"open_id"`
	Nickname   string `json:"nickname"`
	AvatarURL  string `json:"avatar_url"`
	Password   string `json:"password"`
	InviteCode string `json:"invite_code"`
	// Role, when set to "admin", marks the account as an administrator. It is
	// only honoured on explicit admin bootstrap, never on normal C-end register.
	Role string `json:"role"`
}

// CarbonEquivalence is a human-readable equivalence for carbon reduction,
// used by CO-6 to turn abstract kgCO2e into relatable comparisons.
type CarbonEquivalence struct {
	ID         uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	Name       string    `gorm:"column:name;type:varchar(100);not null" json:"name"`
	Unit       string    `gorm:"column:unit;type:varchar(50);not null" json:"unit"`
	Factor     float64   `gorm:"column:factor;type:decimal(10,4);not null" json:"factor"`
	SourceName string    `gorm:"column:source_name;type:varchar(100);not null" json:"source_name"`
	SourceURL  string    `gorm:"column:source_url;type:varchar(255);not null" json:"source_url"`
	Version    string    `gorm:"column:version;type:varchar(20);not null" json:"version"`
	CreatedAt  time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt  time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

func (CarbonEquivalence) TableName() string { return "carbon_equivalences" }
