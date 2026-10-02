package repository

import (
	"errors"
	"time"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"

	"gorm.io/gorm"
)

// ExchangeOrderRepository handles exchange order data access
type ExchangeOrderRepository struct {
	*BaseRepository
}

func NewExchangeOrderRepository(db *gorm.DB) *ExchangeOrderRepository {
	return &ExchangeOrderRepository{NewBaseRepository(db)}
}

// Create creates a new exchange order
func (r *ExchangeOrderRepository) Create(order *model.ExchangeOrder) error {
	order.CreatedAt = time.Now()
	order.UpdatedAt = time.Now()
	order.Status = "PENDING"
	return r.db.Create(order).Error
}

// FindByOrderNo finds order by its unique order number
func (r *ExchangeOrderRepository) FindByOrderNo(orderNo string) (*model.ExchangeOrder, error) {
	var order model.ExchangeOrder
	err := r.db.Where("order_no = ?", orderNo).First(&order).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &order, nil
}

// UpdateStatus updates order status
func (r *ExchangeOrderRepository) UpdateStatus(id uint64, status string, extra map[string]interface{}) error {
	changes := map[string]interface{}{"status": status, "updated_at": time.Now()}
	for k, v := range extra {
		changes[k] = v
	}
	return r.db.Model(&model.ExchangeOrder{}).Where("id = ?", id).Updates(changes).Error
}

// ListByUserID retrieves orders for a user with pagination
func (r *ExchangeOrderRepository) ListByUserID(userID uint64, page, pageSize int) ([]model.ExchangeOrder, int64, error) {
	var orders []model.ExchangeOrder
	var total int64

	r.db.Model(&model.ExchangeOrder{}).Where("user_id = ?", userID).Count(&total)
	offset := (page - 1) * pageSize
	err := r.db.Where("user_id = ?", userID).Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&orders).Error
	return orders, total, err
}

// ListAll retrieves all orders for admin view
func (r *ExchangeOrderRepository) ListAll(page, pageSize int) ([]model.ExchangeOrder, int64, error) {
	var orders []model.ExchangeOrder
	var total int64

	r.db.Model(&model.ExchangeOrder{}).Count(&total)
	offset := (page - 1) * pageSize
	err := r.db.Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&orders).Error
	return orders, total, err
}

// ListAllFilter retrieves paginated orders for the admin view with server-side
// keyword search (order_no), exact status filter, sort and pagination. The
// returned total reflects the filtered count (Count runs after WHERE).
func (r *ExchangeOrderRepository) ListAllFilter(q dto.ListQuery) ([]model.ExchangeOrder, int64, error) {
	var orders []model.ExchangeOrder
	var total int64

	scoped := r.db.Model(&model.ExchangeOrder{})
	if q.Keyword != "" {
		like := "%" + q.Keyword + "%"
		scoped = scoped.Where("order_no LIKE ?", like)
	}
	if q.Status != "" {
		scoped = scoped.Where("status = ?", q.Status)
	}

	if err := scoped.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if err := Apply(scoped, q, orderAllowedSort, "created_at", "DESC").Find(&orders).Error; err != nil {
		return nil, 0, err
	}
	return orders, total, nil
}

// CountByStatus counts orders by status
func (r *ExchangeOrderRepository) CountByStatus(status string) (int64, error) {
	var count int64
	return count, r.db.Model(&model.ExchangeOrder{}).Where("status = ?", status).Count(&count).Error
}

// CountAll returns the total number of exchange orders for the admin overview
// dashboard.
func (r *ExchangeOrderRepository) CountAll() (int64, error) {
	var count int64
	err := r.db.Model(&model.ExchangeOrder{}).Count(&count).Error
	return count, err
}
