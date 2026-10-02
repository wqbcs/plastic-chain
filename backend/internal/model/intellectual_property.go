package model

import "time"

// IntellectualProperty is one 知识产权佐证 record — a 软著 / 专利 / 商标 that the
// team intends to cite in a competition application (创新维度, 20–30% 权重).
//
// # Why this is not a generic IP docketing system
//
// Mature open-source IP managers already exist (phpIP — GPL, Laravel, built for
// patent law firms; thinkphp_fastadmin_ipr — AGPL, enterprise trademark
// portfolios). Both are organised around the thing a firm cares about:
// **renewal deadlines and annuity fees**. Neither knows anything about the
// thing a competition team gets disqualified for.
//
// So this model deliberately borrows only their *stage vocabulary* (filed /
// accepted / granted / rejected / withdrawn) and carries, instead of fee
// schedules, the four fields that competition 资格审查 actually checks:
// 证书号, 受理号, 佐证材料, 是否已转让.
//
// # The rules this model exists to make checkable
//
// Quoting 省级资格及形式审查细则 (广东, 第十七届挑战杯遴选通知, 六.1(2)) —
// wording is near-identical across provinces:
//
//	专利(软著)已授权或通过审核的应提供正式证书。已受理未授权的应提供受理通知书
//	和校内审查材料（需有学校科研管理部门的审核证明）或代理公司的相关证明材料
//	（如发明专利请求书等），以便审核确认申请人中是否有参赛学生成员。
//	已转让的专利作品不得参赛。
//
// and 挑战杯章程 第十八条:
//
//	作品鉴定证书、专利证书及发表的有关作品上的署名均应为第一作者
//
// Every one of those is a hard, mechanical check. The service layer runs them;
// this model just has to keep enough truth around to run them against.
type IntellectualProperty struct {
	ID uint64 `gorm:"primaryKey;autoIncrement" json:"id"`

	// Title is the registered name — 软著全称 / 专利名称. It must match the
	// certificate character-for-character; a "美化过" title on the 申报书 that
	// differs from the certificate is the cheapest way to look like a forgery.
	Title string `gorm:"column:title;type:varchar(200);not null" json:"title"`

	// Kind is one of the IPKind* constants.
	Kind string `gorm:"column:kind;type:varchar(32);not null" json:"kind"`

	// Stage is one of the IPStage* constants — the single field teams are most
	// tempted to round up. See IPService for why the export never merges
	// GRANTED and ACCEPTED into one headline number.
	Stage string `gorm:"column:stage;type:varchar(16);not null;default:'DRAFTING'" json:"stage"`

	// ApplicationNo is 申请号 / 受理号 (专利) or 受理编号 (软著). Required from
	// ACCEPTED onward, because it is what a reviewer types into the official
	// lookup to check the claim.
	ApplicationNo string `gorm:"column:application_no;type:varchar(64);not null;default:''" json:"application_no"`

	// FiledAt is 申请日 / 提交日.
	FiledAt *time.Time `gorm:"column:filed_at" json:"filed_at"`

	// CertificateNo is 证书号 / 登记号 / 授权公告号 — only meaningful once
	// GRANTED. Its presence is the difference between "已授权" and a claim.
	CertificateNo string `gorm:"column:certificate_no;type:varchar(64);not null;default:''" json:"certificate_no"`

	// GrantedAt is 授权日 / 登记日.
	GrantedAt *time.Time `gorm:"column:granted_at" json:"granted_at"`

	// Applicant is 申请人 / 著作权人 — usually the university or the company,
	// rarely the student. Recorded because 权利归属 is a routine defence
	// question ("这个软著是学校的还是你们的?").
	Applicant string `gorm:"column:applicant;type:varchar(200);not null;default:''" json:"applicant"`

	// Transferred marks 已转让. Per the quoted rule this alone disqualifies the
	// record as competition evidence, regardless of how impressive it is.
	Transferred bool `gorm:"column:transferred;type:boolean;not null;default:false" json:"transferred"`

	// CertificateScan is a storage key/path for 证书扫描件 (GRANTED) or
	// 受理通知书扫描件 (ACCEPTED). Empty means the paper exists but has not been
	// collected yet — reported as 缺件, never as "no such document".
	CertificateScan string `gorm:"column:certificate_scan;type:varchar(255);not null;default:''" json:"certificate_scan"`

	// SupportingDocs describes 校内审查材料 / 代理公司证明 / 发明专利请求书 —
	// the extra paperwork an ACCEPTED-but-not-GRANTED record needs so that
	// reviewers can confirm a student is among the applicants.
	SupportingDocs string `gorm:"column:supporting_docs;type:varchar(255);not null;default:''" json:"supporting_docs"`

	// RelatedModule ties the IP back to a concrete part of the platform
	// (AI材质识别 / 链上存证 / 碳普惠核算). 创新维度 scores 技术独创性, and an IP
	// that cannot be pointed at running code invites the "伪创新" verdict.
	RelatedModule string `gorm:"column:related_module;type:varchar(100);not null;default:''" json:"related_module"`

	// Note is free-form; also where a REJECTED/WITHDRAWN record explains itself.
	Note string `gorm:"column:note;type:varchar(255);not null;default:''" json:"note"`

	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName pins the physical table name.
func (IntellectualProperty) TableName() string { return "intellectual_properties" }

// IPInventor is one 发明人 / 著作权人 in signature order.
//
// Ordinal exists solely to make 第一作者必须是学生 checkable. Storing the names
// as a single comma-joined string (the obvious shortcut) would keep the order
// but lose the per-person student flag, and the rule needs both.
type IPInventor struct {
	ID   uint64 `gorm:"primaryKey;autoIncrement" json:"id"`
	IPID uint64 `gorm:"column:ip_id;type:bigint unsigned;not null;index" json:"ip_id"`

	// Ordinal is 1-based signature order. 1 == 第一作者/第一发明人.
	Ordinal int `gorm:"column:ordinal;type:int;not null;default:1" json:"ordinal"`

	// MemberID links to the project roster when the signatory is a team member.
	// When set, Name/IsStudent are re-resolved from project_members at read
	// time so the two records cannot silently drift apart.
	MemberID *uint64 `gorm:"column:member_id;type:bigint unsigned;index" json:"member_id"`

	// Name and IsStudent describe signatories who are not on the roster
	// (合作单位人员、外校学生). Kept as declared values, and the export labels
	// them as such rather than presenting them as verified.
	Name      string `gorm:"column:name;type:varchar(64);not null;default:''" json:"name"`
	IsStudent bool   `gorm:"column:is_student;type:boolean;not null;default:false" json:"is_student"`
}

// TableName pins the physical table name.
func (IPInventor) TableName() string { return "ip_inventors" }

// IP kinds. Values are stable identifiers; display names live in the service.
const (
	IPKindSoftwareCopyright = "SOFTWARE_COPYRIGHT" // 计算机软件著作权
	IPKindInventionPatent   = "INVENTION_PATENT"   // 发明专利
	IPKindUtilityModel      = "UTILITY_MODEL"      // 实用新型专利
	IPKindDesignPatent      = "DESIGN_PATENT"      // 外观设计专利
	IPKindTrademark         = "TRADEMARK"          // 商标
	IPKindOther             = "OTHER"
)

// IP lifecycle stages, ordered from least to most established.
const (
	IPStageDrafting  = "DRAFTING"  // 撰写中，尚未提交
	IPStageFiled     = "FILED"     // 已提交，未获受理通知
	IPStageAccepted  = "ACCEPTED"  // 已受理，未授权
	IPStageGranted   = "GRANTED"   // 已授权/已登记，持证
	IPStageRejected  = "REJECTED"  // 驳回
	IPStageWithdrawn = "WITHDRAWN" // 撤回/放弃
)
