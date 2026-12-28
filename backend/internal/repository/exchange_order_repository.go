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
	return r.CreateTx(r.db, order)
}

// CreateTx creates a new exchange order using the caller-supplied transaction
// handle, so the order row commits or rolls back together with the points
// deduction, the stock decrement and the SPEND ledger row.
func (r *ExchangeOrderRepository) CreateTx(tx *gorm.DB, order *model.ExchangeOrder) error {
	order.CreatedAt = time.Now()
	order.UpdatedAt = time.Now()
	order.Status = "PENDING"
	return tx.Create(order).Error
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

// FindByID finds an order by primary key. It is used after a guarded update
// reports 0 rows to distinguish "not yours / not found" (404) from
// "already completed or cancelled" (409) without ever exposing another user's
// order.
func (r *ExchangeOrderRepository) FindByID(id uint64) (*model.ExchangeOrder, error) {
	var order model.ExchangeOrder
	err := r.db.First(&order, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &order, nil
}

// CompletePendingForUser transitions an order to COMPLETED only when it belongs
// to userID and is still PENDING.
//
// 归属（user_id）与前置状态（PENDING）都在 WHERE 里，是单条条件更新，
// 因此既挡住了 IDOR（B 改不了 A 的单），也挡住了重复核销导致的二次状态变更
// （并发两个核销请求只有一个能拿到 1 行）。返回 0 行时必须由调用方区分
// 404 与 409，不能笼统报成功。
func (r *ExchangeOrderRepository) CompletePendingForUser(id, userID uint64) (int64, error) {
	now := time.Now()
	res := r.db.Model(&model.ExchangeOrder{}).
		Where("id = ? AND user_id = ? AND status = ?", id, userID, "PENDING").
		Updates(map[string]interface{}{
			"status":       "COMPLETED",
			"completed_at": now,
			"updated_at":   now,
		})
	return res.RowsAffected, res.Error
}

// CancelPendingForUser transitions an order to CANCELLED only when it belongs
// to userID and is still PENDING, inside the caller-supplied transaction.
// 与 CompletePendingForUser 同构：归属与前置状态都在 WHERE 里，0 行即失败，
// 调用方不得把 0 行当成成功（否则重复取消会把积分/库存回补两次）。
func (r *ExchangeOrderRepository) CancelPendingForUser(tx *gorm.DB, id, userID uint64) (int64, error) {
	now := time.Now()
	res := tx.Model(&model.ExchangeOrder{}).
		Where("id = ? AND user_id = ? AND status = ?", id, userID, "PENDING").
		Updates(map[string]interface{}{
			"status":     "CANCELLED",
			"updated_at": now,
		})
	return res.RowsAffected, res.Error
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

// ListByUserIDEnriched 返回带商品/自提点展示字段的订单列表，并保持分页。
//
// N+1 约束：固定 2 条 SQL —— 一条 count、一条 LEFT JOIN 预取商品与自提点。
// 订单数从 1 涨到 N 不会增加查询次数；商品或点位被删时用 COALESCE 回空串，
// 不会让整行消失（垫付一个不存在的名称）。
func (r *ExchangeOrderRepository) ListByUserIDEnriched(userID uint64, page, pageSize int) ([]dto.ExchangeOrderView, int64, error) {
	var total int64
	if err := r.db.Table("exchange_orders AS o").
		Where("o.user_id = ?", userID).
		Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var orders []dto.ExchangeOrderView
	err := r.db.Table("exchange_orders AS o").
		Select(`o.id, o.order_no, o.user_id, o.item_id, o.quantity, o.total_points,
			o.pickup_point_id, o.status, o.self_pickup_code, o.pickup_expiry_at,
			o.completed_at, o.created_at, o.updated_at,
			COALESCE(i.name, '') AS item_name,
			COALESCE(i.image_url, '') AS item_image_url,
			COALESCE(i.supply_type, '') AS supply_type,
			COALESCE(p.name, '') AS pickup_point_name`).
		Joins("LEFT JOIN exchange_items AS i ON i.id = o.item_id").
		Joins("LEFT JOIN recovery_points AS p ON p.id = o.pickup_point_id").
		Where("o.user_id = ?", userID).
		Order("o.created_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&orders).Error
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

// ExchangeOrderLabel 已移入 dto 包：它是视图数据，不是持久化模型。

// LabelsByOrderIDs 一次 IN 查询把若干订单的昵称与商品名捞回来，避免后台列表
// 一页 20 行打 40 次单条查询。用 LEFT JOIN：订单引用的用户或商品可能已被删，
// 此时保留空串让上层回落成「用户 #12」这类可读占位，而不是把整行弄丢。
func (r *ExchangeOrderRepository) LabelsByOrderIDs(ids []uint64) (map[uint64]dto.ExchangeOrderLabel, error) {
	out := make(map[uint64]dto.ExchangeOrderLabel, len(ids))
	if len(ids) == 0 {
		return out, nil
	}

	var rows []struct {
		ID           uint64
		UserNickname string
		ItemName     string
	}
	err := r.db.Table("exchange_orders AS o").
		Select("o.id AS id, COALESCE(u.nickname, '') AS user_nickname, COALESCE(i.name, '') AS item_name").
		Joins("LEFT JOIN users AS u ON u.id = o.user_id").
		Joins("LEFT JOIN exchange_items AS i ON i.id = o.item_id").
		Where("o.id IN ?", ids).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	for _, row := range rows {
		out[row.ID] = dto.ExchangeOrderLabel{UserNickname: row.UserNickname, ItemName: row.ItemName}
	}
	return out, nil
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
