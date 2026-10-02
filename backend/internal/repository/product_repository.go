package repository

import (
	"errors"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"

	"gorm.io/gorm"
)

// ProductRepository handles product data access
type ProductRepository struct {
	*BaseRepository
}

func NewProductRepository(db *gorm.DB) *ProductRepository {
	return &ProductRepository{NewBaseRepository(db)}
}

// Create creates a new product
func (r *ProductRepository) Create(product *model.Product) error {
	product.CreatedAt = time.Now()
	product.UpdatedAt = time.Now()
	product.Status = "AVAILABLE"
	return r.db.Create(product).Error
}

// FindByUniqueCode finds product by its unique code (for traceability)
func (r *ProductRepository) FindByUniqueCode(code string) (*model.Product, error) {
	var product model.Product
	err := r.db.Where("unique_code = ?", code).First(&product).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &product, nil
}

// UpdateStatus updates product status
func (r *ProductRepository) UpdateStatus(id uint64, status string) error {
	return r.db.Model(&model.Product{}).Where("id = ?", id).UpdateColumn("status", status).Error
}

// MarkAsExchanged marks product as exchanged and links to order
func (r *ProductRepository) MarkAsExchanged(id uint64, exchangeOrderID, ownerUserID uint64) error {
	return r.db.Model(&model.Product{}).Where("id = ?", id).Updates(map[string]interface{}{
		"status":            "EXCHANGED",
		"exchange_order_id": exchangeOrderID,
		"owner_user_id":     ownerUserID,
		"updated_at":        time.Now(),
	}).Error
}

// ListByStatus retrieves products by status for admin
func (r *ProductRepository) ListByStatus(status string, page, pageSize int) ([]model.Product, int64, error) {
	var products []model.Product
	var total int64

	r.db.Model(&model.Product{}).Where("status = ?", status).Count(&total)
	offset := (page - 1) * pageSize
	err := r.db.Where("status = ?", status).Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&products).Error
	return products, total, err
}
