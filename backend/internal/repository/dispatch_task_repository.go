package repository

import (
	"errors"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"

	"gorm.io/gorm"
)

// DispatchTaskRepository persists dispatch decisions (R12 FE-4).
//
// Every method is limited to WHERE / COUNT / simple Updates — no SQL distance,
// geometry or aggregation functions — so the same code runs against MySQL and
// the pure-Go in-memory sqlite driver used by the contract tests.
type DispatchTaskRepository struct {
	*BaseRepository
}

// NewDispatchTaskRepository builds a DispatchTaskRepository.
func NewDispatchTaskRepository(db *gorm.DB) *DispatchTaskRepository {
	return &DispatchTaskRepository{NewBaseRepository(db)}
}

// Create persists a new dispatch task.
func (r *DispatchTaskRepository) Create(t *model.DispatchTask) error {
	t.CreatedAt = time.Now()
	t.UpdatedAt = time.Now()
	return r.db.Create(t).Error
}

// FindByID retrieves a dispatch task by primary key.
func (r *DispatchTaskRepository) FindByID(id uint64) (*model.DispatchTask, error) {
	var t model.DispatchTask
	if err := r.db.First(&t, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &t, nil
}

// FindByOrder returns the most recent dispatch task for an order (newest first).
func (r *DispatchTaskRepository) FindByOrder(orderID uint64) (*model.DispatchTask, error) {
	var t model.DispatchTask
	err := r.db.Where("source_order_id = ?", orderID).Order("created_at DESC, id DESC").First(&t).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &t, nil
}

// List returns dispatch tasks with pagination, optionally filtered by status.
func (r *DispatchTaskRepository) List(page, pageSize int, status string) ([]model.DispatchTask, int64, error) {
	var tasks []model.DispatchTask
	var total int64
	q := r.db.Model(&model.DispatchTask{})
	if status != "" {
		q = q.Where("status = ?", status)
	}
	q.Count(&total)
	offset := (page - 1) * pageSize
	err := q.Order("created_at DESC, id DESC").Offset(offset).Limit(pageSize).Find(&tasks).Error
	return tasks, total, err
}

// UpdateColumns applies a partial update to a dispatch task (reassign scene).
func (r *DispatchTaskRepository) UpdateColumns(id uint64, cols map[string]interface{}) error {
	cols["updated_at"] = time.Now()
	return r.db.Model(&model.DispatchTask{}).Where("id = ?", id).Updates(cols).Error
}

// CountAssignedTodayByPoint counts dispatch tasks assigned to a point since the
// local midnight. Uses WHERE + COUNT only (no DB date function), so it is
// portable across MySQL and sqlite.
func (r *DispatchTaskRepository) CountAssignedTodayByPoint(pointID uint64) (int64, error) {
	var count int64
	now := time.Now()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	err := r.db.Model(&model.DispatchTask{}).
		Where("assigned_point_id = ? AND created_at >= ?", pointID, start).
		Count(&count).Error
	return count, err
}

// ListSavedCarbonRows returns the saved_carbon_kg of every task in [from, to]
// (inclusive on created_at). Summation is done in Go (see DispatchService) — the
// repository issues no SQL aggregation function.
func (r *DispatchTaskRepository) ListSavedCarbonRows(from, to string) ([]model.DispatchTask, error) {
	var tasks []model.DispatchTask
	q := r.db.Model(&model.DispatchTask{}).Select("saved_carbon_kg")
	if from != "" {
		q = q.Where("created_at >= ?", from)
	}
	if to != "" {
		q = q.Where("created_at <= ?", to)
	}
	err := q.Find(&tasks).Error
	return tasks, err
}
