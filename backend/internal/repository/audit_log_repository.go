package repository

import (
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"gorm.io/gorm"
)

// AuditLogRepository handles audit log persistence.
type AuditLogRepository struct {
	*BaseRepository
}

func NewAuditLogRepository(db *gorm.DB) *AuditLogRepository {
	return &AuditLogRepository{NewBaseRepository(db)}
}

// Create inserts an audit log record.
func (r *AuditLogRepository) Create(log *model.AuditLog) error {
	return r.db.Create(log).Error
}

// ListByFilter returns paginated audit logs matching the filter.
func (r *AuditLogRepository) ListByFilter(actorType, action, resource string, from, to time.Time, page, pageSize int) ([]model.AuditLog, int64, error) {
	var logs []model.AuditLog
	var total int64
	query := r.db.Model(&model.AuditLog{})
	if actorType != "" {
		query = query.Where("actor_type = ?", actorType)
	}
	if action != "" {
		query = query.Where("action = ?", action)
	}
	if resource != "" {
		query = query.Where("resource = ?", resource)
	}
	if !from.IsZero() {
		query = query.Where("created_at >= ?", from)
	}
	if !to.IsZero() {
		query = query.Where("created_at <= ?", to)
	}
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := query.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&logs).Error; err != nil {
		return nil, 0, err
	}
	return logs, total, nil
}

// ActorActivity is one operational footprint row: who did what, when.
//
// Deliberately *not* model.AuditLog — the Before/After columns are TEXT blobs
// holding full request/response snapshots. Dragging them through an export
// path that only needs three scalars would blow up memory on a busy install
// and, worse, risks leaking payload contents into a document handed to judges.
type ActorActivity struct {
	ActorID   uint64    `gorm:"column:actor_id"`
	Action    string    `gorm:"column:action"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

// ActivityByActors returns the operational footprint of the given actors
// inside [start, end].
//
// Empty actorIDs returns an empty slice rather than "everyone": the caller is
// always working from a known roster, and a silent fan-out to the whole table
// would be both a performance trap and a privacy leak.
//
// Day-bucketing is left to the caller (Go side) on purpose — `DATE()` /
// `strftime()` / `DATE_FORMAT()` disagree across SQLite and MySQL, and this
// project runs SQLite in tests but MySQL in production.
func (r *AuditLogRepository) ActivityByActors(actorIDs []uint64, start, end time.Time) ([]ActorActivity, error) {
	if len(actorIDs) == 0 {
		return []ActorActivity{}, nil
	}
	var rows []ActorActivity
	err := r.db.Model(&model.AuditLog{}).
		Select("actor_id", "action", "created_at").
		Where("actor_id IN ?", actorIDs).
		Where("created_at >= ? AND created_at <= ?", start, end).
		Order("created_at ASC").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}
