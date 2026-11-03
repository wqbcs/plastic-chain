package repository

import (
	"errors"
	"time"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"

	"gorm.io/gorm"
)

// ExchangeItemRepository handles mall item data access
type ExchangeItemRepository struct {
	*BaseRepository
}

func NewExchangeItemRepository(db *gorm.DB) *ExchangeItemRepository {
	return &ExchangeItemRepository{NewBaseRepository(db)}
}

// ListActive retrieves active items with pagination. categoryL2 (when non-empty)
// further narrows by secondary category (CO-2 二级类目筛选).
func (r *ExchangeItemRepository) ListActive(page, pageSize int, categoryL2 string) ([]model.ExchangeItem, int64, error) {
	var items []model.ExchangeItem
	var total int64

	// 售罄（stock_quantity <= 0）不再进入 C 端可兑换列表：前端展示「售罄」
	// 却不拦点击，会让用户走到下单才失败。admin 列表仍可见全部库存。
	scoped := r.db.Model(&model.ExchangeItem{}).
		Where("is_active = ?", true).
		Where("stock_quantity > ?", 0)
	if categoryL2 != "" {
		scoped = scoped.Where("category_l2 = ?", categoryL2)
	}
	scoped.Count(&total)
	offset := (page - 1) * pageSize
	err := scoped.Order("sort_order ASC, created_at DESC").Offset(offset).Limit(pageSize).Find(&items).Error
	return items, total, err
}

// FindByID finds item by ID
func (r *ExchangeItemRepository) FindByID(id uint64) (*model.ExchangeItem, error) {
	var item model.ExchangeItem
	err := r.db.First(&item, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &item, nil
}

// DecrementStock decreases stock by quantity inside the caller-supplied
// transaction and returns the number of rows affected.
//
// 这里必须返回 RowsAffected：条件更新在 0 行匹配时 `Error` 依旧是 nil，
// 只判 err 会把「已售罄 / 库存不足」当成成功，形成静默超卖（D4）。
// 0 行 = WHERE 守卫失败，调用方应回滚并返回 409。
func (r *ExchangeItemRepository) DecrementStock(tx *gorm.DB, id uint64, quantity int) (int64, error) {
	res := tx.Model(&model.ExchangeItem{}).
		Where("id = ? AND stock_quantity >= ?", id, quantity).
		UpdateColumn("stock_quantity", gorm.Expr("stock_quantity - ?", quantity))
	return res.RowsAffected, res.Error
}

// IncrementStock adds quantity back to an item's stock inside the
// caller-supplied transaction. 与 DecrementStock 对称，供取消兑换回补库存。
// 返回 RowsAffected，0 行表示商品行不存在（调用方应整笔回滚）。
func (r *ExchangeItemRepository) IncrementStock(tx *gorm.DB, id uint64, quantity int) (int64, error) {
	res := tx.Model(&model.ExchangeItem{}).
		Where("id = ?", id).
		UpdateColumn("stock_quantity", gorm.Expr("stock_quantity + ?", quantity))
	return res.RowsAffected, res.Error
}

// ListAdmin retrieves all items for admin management
func (r *ExchangeItemRepository) ListAdmin(page, pageSize int) ([]model.ExchangeItem, int64, error) {
	var items []model.ExchangeItem
	var total int64

	r.db.Model(&model.ExchangeItem{}).Count(&total)
	offset := (page - 1) * pageSize
	err := r.db.Order("sort_order ASC, created_at DESC").Offset(offset).Limit(pageSize).Find(&items).Error
	return items, total, err
}

// ListAdminFilter retrieves paginated items for the admin view with server-side
// keyword search (name OR category), exact is_active filter, sort and
// pagination. The returned total reflects the filtered count (Count runs after
// WHERE). The default sort is sort_order ASC.
func (r *ExchangeItemRepository) ListAdminFilter(q dto.ListQuery) ([]model.ExchangeItem, int64, error) {
	var items []model.ExchangeItem
	var total int64

	scoped := r.db.Model(&model.ExchangeItem{})
	if q.Keyword != "" {
		like := "%" + q.Keyword + "%"
		scoped = scoped.Where("name LIKE ? OR category LIKE ? OR category_l2 LIKE ?", like, like, like)
	}
	if q.Category != "" {
		scoped = scoped.Where("category = ?", q.Category)
	}
	if q.CategoryL2 != "" {
		scoped = scoped.Where("category_l2 = ?", q.CategoryL2)
	}
	// is_active is three-state (Q4): "" = default only on-shelf; "true"/"false"
	// filter explicitly; "all" = no is_active filter at all.
	switch q.IsActive {
	case "": // 默认仅上架
		scoped = scoped.Where("is_active = ?", true)
	case "true":
		scoped = scoped.Where("is_active = ?", true)
	case "false":
		scoped = scoped.Where("is_active = ?", false)
	case "all": // 不过滤
	}

	if err := scoped.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if err := Apply(scoped, q, itemAllowedSort, "sort_order", "ASC").Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// Create creates a new exchange item
func (r *ExchangeItemRepository) Create(item *model.ExchangeItem) error {
	item.CreatedAt = time.Now()
	item.UpdatedAt = time.Now()
	return r.db.Create(item).Error
}

// Update updates item fields
func (r *ExchangeItemRepository) Update(id uint64, changes map[string]interface{}) error {
	changes["updated_at"] = time.Now()
	return r.db.Model(&model.ExchangeItem{}).Where("id = ?", id).Updates(changes).Error
}

// Delete removes an item (soft)
func (r *ExchangeItemRepository) Delete(id uint64) error {
	return r.db.Model(&model.ExchangeItem{}).Where("id = ?", id).UpdateColumn("is_active", false).Error
}

// CountAll returns the total number of exchange items (including inactive) for
// the admin overview dashboard.
func (r *ExchangeItemRepository) CountAll() (int64, error) {
	var count int64
	err := r.db.Model(&model.ExchangeItem{}).Count(&count).Error
	return count, err
}
