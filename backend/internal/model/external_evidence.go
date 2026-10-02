package model

import "time"

// ExternalEvidence is a piece of evidence that did NOT come out of this
// platform: a stamped 试点报告, a 合作单位证明, a 媒体报道, a 用户反馈, a
// 合作协议. The platform cannot generate these — teams collect them offline.
//
// # Why the platform stores them at all
//
// Not to be a file cabinet. Paperless-ngx / Papra / Warracker already do
// document management far better than we ever would, and copying them would
// add nothing. The one thing none of them can do is answer the question that
// actually decides a defence:
//
//	「你这份盖章证明上写的数字，和你系统导出的数字对得上吗？」
//
// A 合作单位证明 claiming 5 吨 next to an evidence package exporting 3.2 吨
// is not a rounding problem — under 挑战杯章程第二十五条 it reads as 伪造证明
// 材料, and 第二十六条 gives anyone 30 days after the award to file a
// challenge, with a confirmed finding stripping the award AND recomputing the
// school's team score. So every external claim carries its numeric assertion
// and the exact scope it applies to, and the platform recomputes its own
// figure for that same scope before submission rather than after.
//
// # Scope semantics
//
// ScopeStart/ScopeEnd bound the period the document speaks about — which is
// often NOT the reporting window of the evidence package. ScopePointIDs
// narrows to specific stations (a 单位证明 usually covers only that unit's
// stations); empty means platform-wide. A claim with no resolvable scope
// cannot be reconciled, and that fact is reported as its own outcome rather
// than quietly passing.
type ExternalEvidence struct {
	ID    uint64 `gorm:"primaryKey" json:"id"`
	Kind  string `gorm:"size:32;index" json:"kind"`
	Title string `gorm:"size:255" json:"title"`

	// Issuer is the stamping unit / publishing outlet. An unsigned document
	// proves nothing, so this being blank is itself a finding.
	Issuer   string     `gorm:"size:255" json:"issuer"`
	IssuedAt *time.Time `json:"issued_at"`

	// --- the numeric assertion printed on the document -------------------
	//
	// ClaimMetric is empty for qualitative evidence (a 媒体报道 that praises
	// the project without citing figures). That is legitimate and must not be
	// treated as a defect — it is simply not reconcilable.
	ClaimMetric string  `gorm:"size:32" json:"claim_metric"`
	ClaimValue  float64 `json:"claim_value"`
	ClaimUnit   string  `gorm:"size:16" json:"claim_unit"`

	ScopeStart    *time.Time `json:"scope_start"`
	ScopeEnd      *time.Time `json:"scope_end"`
	ScopePointIDs string     `gorm:"size:512" json:"scope_point_ids"` // 逗号分隔；空=全平台
	ScopeNote     string     `gorm:"size:255" json:"scope_note"`

	// --- the artefact itself ---------------------------------------------
	ScanFile  string `gorm:"size:255" json:"scan_file"`
	PublicURL string `gorm:"size:512" json:"public_url"`

	// Confidential marks material that must NOT travel inside the exported
	// package — a 用户证明 carrying a phone number, an unpublished partner
	// agreement. The row still appears in the ledger (hiding it would defeat
	// the audit), but the export says "另行提供" instead of the file path.
	Confidential bool `json:"confidential"`

	Note      string    `gorm:"size:512" json:"note"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (ExternalEvidence) TableName() string { return "external_evidences" }

// Evidence kinds.
const (
	EvidenceKindPilotReport      = "PILOT_REPORT"      // 试点/落地报告
	EvidenceKindOrgCertificate   = "ORG_CERTIFICATE"   // 合作单位盖章证明
	EvidenceKindMediaReport      = "MEDIA_REPORT"      // 媒体报道
	EvidenceKindUserTestimony    = "USER_TESTIMONY"    // 用户/受益人反馈
	EvidenceKindPartnerAgreement = "PARTNER_AGREEMENT" // 合作协议/意向书
	EvidenceKindAward            = "AWARD"             // 外部获奖/表彰
	EvidenceKindOther            = "OTHER"
)

// Reconcilable metrics. These map 1:1 onto figures the platform already
// exports, deliberately — inventing a metric the evidence package does not
// publish would produce a number nobody can cross-check.
const (
	EvidenceMetricWeightKg       = "WEIGHT_KG"       // 核证回收重量
	EvidenceMetricCarbonKg       = "CARBON_KG"       // 核证减碳量
	EvidenceMetricVerifiedOrders = "VERIFIED_ORDERS" // 核证订单数
	EvidenceMetricOrders         = "ORDERS"          // 订单总数
	EvidenceMetricParticipants   = "PARTICIPANTS"    // 参与用户数(去重)
	EvidenceMetricPoints         = "POINTS"          // 回收点数量
)
