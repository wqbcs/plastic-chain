package model

import "time"

// BatchPassport is the EU Digital Product Passport (DPP) record for a single
// ProductionBatch. One row per batch (UNIQUE on batch_no); updated in place
// whenever the batch advances through the PENDING→SHIPPED pipeline.
//
// Data model mirrors ESPR / EU 2024/1781 core categories AND GB/T 24067-2024
// (等同 ISO 14067:2018) compliance requirements:
//
//   - Identity: batch_no, product_name, material_type, product_id (GTIN per EN 18219)
//   - Provenance: org_id (processor), recycling_order_id (feedstock source)
//   - Registry: registry_id (EU DPP registry assignment per EN 18222)
//   - Composition: recycled_content_pct (0–100), material_type is the coarse
//     grain; specific recycled material is the product_name
//   - Environment: carbon_footprint_kg (computed at DONE, cradle-to-gate),
//     input_kg/output_kg (dual metering), yield_rate = output/input
//   - Compliance (ESPR): certified flag + cert_no/cert_type pulled from the
//     processor's OrganizationCert record at resolve time
//   - Compliance (GB/T 24067): boundary, standard_version, pcr_reference,
//     uncertainty_note, cutoff_note, allocation_method, primary_data_pct,
//     temporal_scope, geo_scope, biogenic_carbon_kg
//   - DPP 2025+: recyclability_grade (A-E), substance_of_concern flags,
//     disposal_instructions (structured), end_of_life_pathway
//   - Integrity: seal_hash (HMAC-SHA256 over the canonical envelope; set on
//     DONE, immutable after), algo (key-id suffix from certseal, e.g.
//     "HMAC-SHA256-CHAIN-V1/k1")
//
// Compliance note: ESPR explicitly forbids storing PII in the DPP
// (art. 5(3)). This record carries only business metadata; no user email,
// phone, or address fields are present.
type BatchPassport struct {
	ID                 uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	BatchNo            string    `gorm:"column:batch_no;type:varchar(32);not null;uniqueIndex" json:"batch_no"`
	OrgID              uint64    `gorm:"column:org_id;type:bigint unsigned;not null;index" json:"org_id"`
	RecyclingOrderID   uint64    `gorm:"column:recycling_order_id;type:bigint unsigned" json:"recycling_order_id"`
	MaterialType       string    `gorm:"column:material_type;type:varchar(16);not null" json:"material_type"`
	ProductName        string    `gorm:"column:product_name;type:varchar(100);not null" json:"product_name"`
	// ProductID is the GTIN-14 per EN 18219:2026 — the unique product
	// identifier that connects the DPP to the GS1 ecosystem and enables
	// ReadDPPByProductId (EN 18222 §5.2).
	ProductID string `gorm:"column:product_id;type:varchar(20);default:'';index" json:"product_id,omitempty"`
	// RegistryID is the EU DPP registry assignment per EN 18222 §5.7
	// (PostNewDPPToRegistry). Set by the registry integration layer; empty
	// until successfully registered.
	RegistryID string `gorm:"column:registry_id;type:varchar(64);default:''" json:"registry_id,omitempty"`
	InputKg    float64 `gorm:"column:input_kg;type:decimal(10,2);not null;default:0" json:"input_kg"`
	OutputKg   float64 `gorm:"column:output_kg;type:decimal(10,2);not null;default:0" json:"output_kg"`
	RecycledContentPct float64 `gorm:"column:recycled_content_pct;type:decimal(5,2);not null;default:100" json:"recycled_content_pct"` // %
	CarbonFootprintKg  float64 `gorm:"column:carbon_footprint_kg;type:decimal(10,4);not null;default:0" json:"carbon_footprint_kg"`
	Certified          *bool     `gorm:"column:certified;type:boolean" json:"certified"`
	CertNo             string    `gorm:"column:cert_no;type:varchar(64);default:''" json:"cert_no"`
	CertType           string    `gorm:"column:cert_type;type:varchar(32);default:''" json:"cert_type"`
	SealHash           string    `gorm:"column:seal_hash;type:varchar(64);default:''" json:"seal_hash"`
	Algo               string    `gorm:"column:algo;type:varchar(64);default:''" json:"algo"`
	// EidasSealHash is the base64-encoded CMS SignedData from eIDAS AdES
	// (S25). When present, the passport has a legal-entity-bound seal on top
	// of the HMAC. Empty means HMAC-only (eIDAS disabled or key not configured).
	EidasSealHash      string    `gorm:"column:eidas_seal_hash;type:text" json:"eidas_seal_hash,omitempty"`
	// EidasSealPayload is the exact byte sequence covered by EidasSealHash —
	// the canonical JSON of the eidas.SealInput at seal time. Without it the
	// RSA signature cannot be verified at all (SealInput carries IssuedAt,
	// which is not persisted anywhere else). Rows sealed before this column
	// existed keep it empty and must be reported as "indeterminate" rather
	// than "valid" — see service.VerifyDPP.
	EidasSealPayload   string    `gorm:"column:eidas_seal_payload;type:text" json:"eidas_seal_payload,omitempty"`
	// DppSignatures 是护照的对外 Ed25519 签名（ADR-032）—— **落库，不现算**。
	//
	// 为什么必须落库：若签名在每次读取时现算，那么「改库」之后下一次请求会
	// 得到一个与改后内容匹配的新签名，签名就从「平台当时的承诺」退化成
	// 「平台此刻愿意签的话」——第三方验得越认真，被骗得越彻底。
	// 落库之后，改库不会带来新签名，第三方一验就露。
	//
	// 内容发生实质性变化（DONE → SHIPPED、合规字段补齐）时由 service 重签并覆盖：
	// 历史防篡改由 HMAC 哈希链负责，签名只负责「这份内容 + 这个时间点是平台承诺过的」。
	DppSignatures string `gorm:"column:dpp_signatures;type:text" json:"dpp_signatures,omitempty"`
	Status             string    `gorm:"column:status;type:varchar(16);not null;default:'PENDING';index" json:"status"`
	// GB/T 24067-2024 (ISO 14067) compliance fields. All optional; empty
	// values are skipped by buildEnvelope so the HMAC remains stable across
	// partial updates.
	Boundary            string  `gorm:"column:boundary;type:varchar(32);default:''" json:"boundary"`                // e.g. "CRADLE_TO_GATE"
	StandardVersion     string  `gorm:"column:standard_version;type:varchar(32);default:''" json:"standard_version"` // e.g. "GB/T 24067-2024"
	PcrReference        string  `gorm:"column:pcr_reference;type:varchar(255);default:''" json:"pcr_reference"`     // PCR document ref
	UncertaintyNote     string  `gorm:"column:uncertainty_note;type:text" json:"uncertainty_note"`                  // data uncertainty
	CutoffNote          string  `gorm:"column:cutoff_note;type:varchar(255);default:''" json:"cutoff_note"`         // cut-off criteria
	AllocationMethod    string  `gorm:"column:allocation_method;type:varchar(32);default:''" json:"allocation_method"`
	PrimaryDataPct      float64 `gorm:"column:primary_data_pct;type:decimal(5,2);default:0" json:"primary_data_pct"` // %
	TemporalScope       string  `gorm:"column:temporal_scope;type:varchar(32);default:''" json:"temporal_scope"`     // e.g. "2024-2025"
	GeoScope            string  `gorm:"column:geo_scope;type:varchar(64);default:''" json:"geo_scope"`               // e.g. "CN"
	BiogenicCarbonKg    float64 `gorm:"column:biogenic_carbon_kg;type:decimal(10,4);default:0" json:"biogenic_carbon_kg"`
	// ===== EU DPP 2025+ Compliance Fields =====
	// RecyclabilityGrade is the PPWR recyclability classification (A-E).
	// A = Fully recyclable, E = Not recyclable.
	RecyclabilityGrade string `gorm:"column:recyclability_grade;type:varchar(2);default:''" json:"recyclability_grade,omitempty"`
	// SubstanceOfConcern flags whether the material contains PFAS, heavy metals,
	// or other regulated substances. Comma-separated list, empty if clean.
	SubstanceOfConcern string `gorm:"column:substance_of_concern;type:varchar(255);default:''" json:"substance_of_concern,omitempty"`
	// DisposalInstructions is structured end-of-life guidance per ESPR Annex III.
	// JSON array of {action, material, method, region} objects.
	DisposalInstructions string `gorm:"column:disposal_instructions;type:text" json:"disposal_instructions,omitempty"`
	// EndOfLifePathway describes the primary disposal pathway (RECYCLE/COMPOST/INCINERATE/LANDFILL).
	EndOfLifePathway string `gorm:"column:end_of_life_pathway;type:varchar(32);default:''" json:"end_of_life_pathway,omitempty"`
	// VersionHistory tracks all DPP updates for audit trail.
	VersionHistory string `gorm:"column:version_history;type:text" json:"version_history,omitempty"`
	// RetainedUntil is the date when DPP data retention expires per ESPR Art. 5(4).
	// Set to CreatedAt + 15 years (10-year minimum + 5-year audit buffer).
	RetainedUntil *time.Time `gorm:"column:retained_until;type:datetime" json:"retained_until,omitempty"`
	// ArchiveStatus tracks retention state for lifecycle management.
	// Values: ACTIVE, EXPIRING, EXPIRED.
	ArchiveStatus string `gorm:"column:archive_status;type:varchar(16);default:'ACTIVE'" json:"archive_status,omitempty"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName pins the physical table name.
func (BatchPassport) TableName() string { return "batch_passports" }

// PassportStatus constants. Mirror the production batch state machine; only
// DONE/SHIPPED carry a seal because that's when all fields are final.
const (
	PassportPending   = "PENDING"
	PassportProducing = "PRODUCING"
	PassportDone      = "DONE"
	PassportShipped   = "SHIPPED"
)

// ===== EU DPP 2025+ Compliance Constants =====

// RecyclabilityGrade is the PPWR recyclability classification (A-E).
// A = Fully recyclable, B = Mostly recyclable, C = Recyclable with conditions,
// D = Poorly recyclable, E = Not recyclable.
type RecyclabilityGrade string

const (
	RecyclabilityA = RecyclabilityGrade("A") // Fully recyclable
	RecyclabilityB = RecyclabilityGrade("B") // Mostly recyclable
	RecyclabilityC = RecyclabilityGrade("C") // Recyclable with conditions
	RecyclabilityD = RecyclabilityGrade("D") // Poorly recyclable
	RecyclabilityE = RecyclabilityGrade("E") // Not recyclable
)

// IsRecyclable checks if the grade meets minimum EU recycling thresholds.
func (g RecyclabilityGrade) IsRecyclable() bool {
	return g == RecyclabilityA || g == RecyclabilityB || g == RecyclabilityC
}

// EndOfLifePathway describes the primary disposal pathway.
type EndOfLifePathway string

const (
	PathwayRecycle       = "RECYCLE"
	PathwayCompost       = "COMPOST"
	PathwayIncinerate    = "INCINERATE"
	PathwayLandfill      = "LANDFILL"
	PathwayReuse         = "REUSE"
)

// SubstanceOfConcern constants for PPWR compliance.
const (
	SubstancePFAS        = "PFAS"
	SubstanceHeavyMetals = "HEAVY_METALS"
	SubstanceBFR         = "BFR"
	SubstancePhthalates  = "PHTHALATES"
	SubstanceNone        = ""
)
