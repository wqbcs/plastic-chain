package model

import "time"

// ProductionBatch is a single processing run at a PROCESSING_SHOP organization
// (FE-2 · R3/R4/R9). It tracks a raw-material → recycled-granule conversion with
// dual metering (InputKg raw / OutputKg granule), an explicit forward-only
// state machine, and a generated finished-good trace code bound to the
// provenance chain via SourceRecordID. See docs/R12-third-wave-ARCHITECTURE.md §2.1.1.
type ProductionBatch struct {
	ID               uint64  `gorm:"primaryKey;autoIncrement" json:"id"`
	BatchNo          string  `gorm:"column:batch_no;type:varchar(32);not null;uniqueIndex" json:"batch_no"`          // PB-{YYYYMMDD}-{rand6}
	OrgID            uint64  `gorm:"column:org_id;type:bigint unsigned;not null;index" json:"org_id"`                // 加工坊 Organization(id, type=PROCESSING_SHOP)
	RecyclingOrderID uint64  `gorm:"column:recycling_order_id;type:bigint unsigned;index" json:"recycling_order_id"` // 可空，分配来源
	SourceRecordID   uint64  `gorm:"column:source_record_id;type:bigint unsigned;index" json:"source_record_id"`     // 原料批次溯源节点(复用 SourceRecord)
	MaterialType     string  `gorm:"column:material_type;type:varchar(16);not null" json:"material_type"`
	InputKg          float64 `gorm:"column:input_kg;type:decimal(10,2);not null;default:0" json:"input_kg"`   // 原料重量
	OutputKg         float64 `gorm:"column:output_kg;type:decimal(10,2);not null;default:0" json:"output_kg"` // 再生颗粒重量
	ProductName      string  `gorm:"column:product_name;type:varchar(100);not null;default:''" json:"product_name"`
	OperatorID       uint64  `gorm:"column:operator_id;type:bigint unsigned" json:"operator_id"`
	Status           string  `gorm:"column:status;type:varchar(16);not null;default:'PENDING';index" json:"status"` // PENDING/PRODUCING/DONE/SHIPPED
	// TraceCode is the finished-good trace code (R9), generated when the batch
	// reaches DONE. Uniqueness is enforced at write-time by
	// ProductionBatchRepository.ExistsTraceCode (called from RecordOutput) rather
	// than a DB unique index, because pending batches legitimately carry an empty
	// trace_code and SQLite/MySQL both reject multiple empty strings under a
	// unique index — which would block creating a second pending batch.
	TraceCode string    `gorm:"column:trace_code;type:varchar(20)" json:"trace_code"`
	Remark    string    `gorm:"column:remark;type:varchar(255);default:''" json:"remark"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName pins the physical table name.
func (ProductionBatch) TableName() string { return "production_batches" }

// Production batch state-machine constants. The machine is forward-only:
// PENDING → PRODUCING → DONE → SHIPPED.
const (
	BatchPending   = "PENDING"
	BatchProducing = "PRODUCING"
	BatchDone      = "DONE"
	BatchShipped   = "SHIPPED"
)

// BatchTransitionOrder is the canonical linear order of the batch state machine.
var BatchTransitionOrder = []string{BatchPending, BatchProducing, BatchDone, BatchShipped}

// batchStatusIndex returns the position of a status in BatchTransitionOrder, or -1.
func batchStatusIndex(s string) int {
	for i, v := range BatchTransitionOrder {
		if v == s {
			return i
		}
	}
	return -1
}

// BatchCanTransition reports whether a move from→to is allowed. Only a single
// forward step is permitted (no skips, no backward moves).
func BatchCanTransition(from, to string) bool {
	if from == to {
		return false
	}
	fromIdx := batchStatusIndex(from)
	toIdx := batchStatusIndex(to)
	if fromIdx < 0 || toIdx < 0 {
		return false
	}
	return toIdx == fromIdx+1
}
