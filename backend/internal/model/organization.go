package model

import "time"

// Organization type constants. The Type column is varchar(16) — adding
// PROCESSING_SHOP stays well within the limit (R12 第三波 FE-2).
const (
	OrgTypeSchool         = "SCHOOL"
	OrgTypeOrg            = "ORG"
	OrgTypeEnterprise     = "ENTERPRISE"
	OrgTypeCommunity      = "COMMUNITY"
	OrgTypeGovernment     = "GOVERNMENT"
	OrgTypeProcessingShop = "PROCESSING_SHOP" // R12 第三波 FE-2：加工坊协作端（复用 Organization，不另建表）
)

// Organization 组织实体（school/org/enterprise/community/government/processing_shop），支撑
// SP-3 跨校/跨组织联赛榜的层级聚合。R12 第二波新增（docs/R12-second-wave-ARCHITECTURE.md §3.2）。
type Organization struct {
	ID     uint64 `gorm:"primaryKey;autoIncrement" json:"id"`
	Name   string `gorm:"column:name;type:varchar(100);not null" json:"name"`
	Type   string `gorm:"column:type;type:varchar(16);not null;default:'SCHOOL'" json:"type"`     // SCHOOL/ORG/ENTERPRISE/COMMUNITY/GOVERNMENT/PROCESSING_SHOP
	Status string `gorm:"column:status;type:varchar(16);not null;default:'ACTIVE'" json:"status"` // ACTIVE/INACTIVE

	// ===== R12 CO-3 溯源生产者认证（认证主体复用 Organization，type∈{PROCESSING_SHOP,ENTERPRISE}） =====
	// Certified 标记该组织是否为「已认证生产者」（C 端溯源页据此展示徽标）。
	Certified      bool       `gorm:"column:certified;type:boolean;default:false" json:"certified"`
	CertType       string     `gorm:"column:cert_type;type:varchar(32)" json:"cert_type"`                // RCS / GRS / 企业自查 / ESG
	CertNo         string     `gorm:"column:cert_no;type:varchar(64)" json:"cert_no"`                    // 生产者认证编号
	CertIssuedAt   *time.Time `gorm:"column:cert_issued_at;type:date" json:"cert_issued_at"`             // 发证日期（date）
	CertExpiresAt  *time.Time `gorm:"column:cert_expires_at;type:date" json:"cert_expires_at"`           // 有效期至（date）
	CertLogoURL    string     `gorm:"column:cert_logo_url;type:varchar(255)" json:"cert_logo_url"`       // 认证徽标外链（http/https）
	FactoryTourURL string     `gorm:"column:factory_tour_url;type:varchar(255)" json:"factory_tour_url"` // 工厂参观视频外链（http/https）

	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName pins the physical table name.
func (Organization) TableName() string { return "organizations" }

// utc8Zone is the canonical server timezone (docs §6.5: time uniformly UTC+8).
// It is declared locally in the model package so the entities stay free of a
// service-layer import cycle.
var utc8Zone = time.FixedZone("UTC+8", 8*3600)

// IsExpired reports whether the organization's producer certification has lapsed
// (CO-3 灰态口径，§7.4). An org is expired only when it is currently Certified,
// carries an expiry date, and that date is strictly before today's UTC+8
// midnight. The method NEVER mutates the record — the grey state is a view.
func (o *Organization) IsExpired() bool {
	if !o.Certified || o.CertExpiresAt == nil {
		return false
	}
	now := time.Now().In(utc8Zone)
	todayMidnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, utc8Zone)
	return o.CertExpiresAt.Before(todayMidnight)
}

// ContestTemplate 赛事模板（SP-5 赛事配置中心）。赛季窗存本行（多模板并存，
// 不复用全局 team:season），支撑校园碳中和 / 班级宿舍 / 企业 ESG 多场景。
type ContestTemplate struct {
	ID             uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	Name           string    `gorm:"column:name;type:varchar(100);not null" json:"name"`
	Scene          string    `gorm:"column:scene;type:varchar(32);not null" json:"scene"`                    // CAMPUS_CARBON/CLASS_DORM/ENTERPRISE_ESG/GOV_CARBON
	Metric         string    `gorm:"column:metric;type:varchar(16);not null;default:'carbon'" json:"metric"` // points/carbon
	SeasonStart    time.Time `gorm:"column:season_start;not null" json:"season_start"`
	SeasonEnd      time.Time `gorm:"column:season_end;not null" json:"season_end"`
	RewardPoints   int       `gorm:"column:reward_points;type:int;not null;default:0" json:"reward_points"`
	RewardType     string    `gorm:"column:reward_type;type:varchar(16);default:'POINTS'" json:"reward_type"`    // POINTS/PRODUCT
	CertificateRef string    `gorm:"column:certificate_ref;type:varchar(128);default:''" json:"certificate_ref"` // 复用 SP-2 证书导出引用
	Status         string    `gorm:"column:status;type:varchar(16);not null;default:'DRAFT'" json:"status"`      // DRAFT/ACTIVE
	CreatedAt      time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt      time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName pins the physical table name.
func (ContestTemplate) TableName() string { return "contest_templates" }

// ContestTemplateOrg 模板↔组织多对多关联（SP-5 参赛组织范围）。
type ContestTemplateOrg struct {
	ID             uint64 `gorm:"primaryKey;autoIncrement" json:"id"`
	TemplateID     uint64 `gorm:"column:template_id;type:bigint unsigned;not null;index" json:"template_id"`
	OrganizationID uint64 `gorm:"column:organization_id;type:bigint unsigned;not null;index" json:"organization_id"`
}

// TableName pins the physical table name.
func (ContestTemplateOrg) TableName() string { return "contest_template_orgs" }
