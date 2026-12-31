package repository

import (
	"errors"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"

	"gorm.io/gorm"
)

// AppealRepository manages the user appeal tickets (FE-10).
type AppealRepository struct {
	*BaseRepository
}

func NewAppealRepository(db *gorm.DB) *AppealRepository {
	return &AppealRepository{NewBaseRepository(db)}
}

// Create persists a new appeal ticket.
func (r *AppealRepository) Create(a *model.Appeal) error {
	a.CreatedAt = time.Now()
	a.UpdatedAt = time.Now()
	if a.Status == "" {
		a.Status = model.AppealOpen
	}
	return r.db.Create(a).Error
}

// FindByID retrieves one appeal by primary key, or errcode.ErrNotFound.
func (r *AppealRepository) FindByID(id uint64) (*model.Appeal, error) {
	var a model.Appeal
	err := r.db.First(&a, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &a, nil
}

// ListByUser returns a user's own appeals, newest first (C 端「我的申诉」).
func (r *AppealRepository) ListByUser(userID uint64, page, pageSize int) ([]model.Appeal, int64, error) {
	var out []model.Appeal
	var total int64
	q := r.db.Model(&model.Appeal{}).Where("user_id = ?", userID)
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	err := q.Order("created_at DESC").Order("id DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).Find(&out).Error
	return out, total, err
}

// ListAll returns admin tickets, optionally filtered by status, newest first.
func (r *AppealRepository) ListAll(status string, page, pageSize int) ([]model.Appeal, int64, error) {
	var out []model.Appeal
	var total int64
	q := r.db.Model(&model.Appeal{})
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	err := q.Order("created_at DESC").Order("id DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).Find(&out).Error
	return out, total, err
}

// CountOpenByOrder 返回同一回收单当前仍处于 OPEN 的申诉数，用于防止重复申诉。
func (r *AppealRepository) CountOpenByOrder(orderID uint64) (int64, error) {
	var n int64
	err := r.db.Model(&model.Appeal{}).
		Where("order_id = ? AND status = ?", orderID, model.AppealOpen).
		Count(&n).Error
	return n, err
}

// Resolve persists an admin adjudication: status / handler / resolution / resolved_at.
// 状态合法性由 service 层 AppealCanTransition 把关，仓储只负责落库。
func (r *AppealRepository) Resolve(id, handlerID uint64, status, resolution string, resolvedAt time.Time) error {
	res := r.db.Model(&model.Appeal{}).Where("id = ?", id).Updates(map[string]interface{}{
		"status":       status,
		"handler_id":   handlerID,
		"resolution":   resolution,
		"resolved_at": resolvedAt,
		"updated_at":   time.Now(),
	})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errcode.ErrNotFound
	}
	return nil
}

// CountByStatus groups appeals by status for the admin overview.
func (r *AppealRepository) CountByStatus() (map[string]int64, error) {
	type row struct {
		Status string
		Cnt    int64
	}
	var rows []row
	err := r.db.Model(&model.Appeal{}).
		Select("status, COUNT(*) AS cnt").
		Group("status").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(rows))
	for _, x := range rows {
		out[x.Status] = x.Cnt
	}
	return out, nil
}
