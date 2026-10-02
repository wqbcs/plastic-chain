package model

import "time"

// DispatchTask records a single dispatch decision (R12 FE-4 智能派单 / 分布式微循环调度).
//
// It is intentionally a *decision log*: it never mutates the RecyclingOrder or
// RecoveryPoint state machines. On manual reassign we only sync the order's
// `recovery_point_id` column (one column) and append a MANUAL_OVERRIDE task.
//
// All distance / capacity / carbon math lives in the service layer (Go), so the
// repository only ever issues WHERE / COUNT queries — no SQL distance, geometry
// or aggregation functions — keeping the code portable across MySQL and the
// in-memory sqlite driver used by the tests.
type DispatchTask struct {
	ID                uint64  `gorm:"primaryKey;autoIncrement" json:"id"`
	SourceType        string  `gorm:"column:source_type;type:varchar(16);not null;default:'RECYCLE'" json:"source_type"` // RECYCLE / PRODUCTION
	SourceOrderID     uint64  `gorm:"column:source_order_id;type:bigint unsigned;not null;index" json:"source_order_id"`
	UserID            uint64  `gorm:"column:user_id;type:bigint unsigned;not null;index" json:"user_id"`
	OriginLat         float64 `gorm:"column:origin_lat;type:decimal(10,7);not null;default:0" json:"origin_lat"`
	OriginLng         float64 `gorm:"column:origin_lng;type:decimal(10,7);not null;default:0" json:"origin_lng"`
	AssignedPointID   uint64  `gorm:"column:assigned_point_id;type:bigint unsigned;not null;index" json:"assigned_point_id"`
	AssignedDistanceM float64 `gorm:"column:assigned_distance_m;type:decimal(12,2);not null;default:0" json:"assigned_distance_m"`
	// CandidateJSON stores a JSON snapshot of the Top-N candidate points
	// (point_id / name / distance_m / remaining_kg) for audit + baseline recompute.
	CandidateJSON string `gorm:"column:candidate_json;type:text" json:"candidate_json"`
	// SavedCarbonKg is the implicit (avoided) carbon reduction of this dispatch,
	// computed by the Q2 formula. It lives ONLY here + the ops summary — never in
	// a personal CarbonAccount.
	SavedCarbonKg float64   `gorm:"column:saved_carbon_kg;type:decimal(12,4);not null;default:0" json:"saved_carbon_kg"`
	Status        string    `gorm:"column:status;type:varchar(16);not null;default:'ASSIGNED'" json:"status"` // RECOMMENDED / ASSIGNED / MANUAL_OVERRIDE
	OperatorID    uint64    `gorm:"column:operator_id;type:bigint unsigned;not null;default:0" json:"operator_id"`
	Note          string    `gorm:"column:note;type:varchar(255);default:''" json:"note"`
	CreatedAt     time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt     time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName pins the physical table name.
func (DispatchTask) TableName() string { return "dispatch_tasks" }

// Dispatch-task status constants (state machine decoupled from the order status).
const (
	DispatchStatusRecommended    = "RECOMMENDED"
	DispatchStatusAssigned       = "ASSIGNED"
	DispatchStatusManualOverride = "MANUAL_OVERRIDE"
)

// Dispatch-task source-type constants. PRODUCTION is reserved for R13 (加工坊反向集运).
const (
	DispatchSourceRecycle    = "RECYCLE"
	DispatchSourceProduction = "PRODUCTION"
)
