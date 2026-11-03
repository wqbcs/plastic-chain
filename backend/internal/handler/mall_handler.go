package handler

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/plastic-chain/backend/pkg/response"
)

// pickupCodeAlphabet 是自提码/订单随机后缀的字符表：32 个字符，去掉 0/O/1/I
// 等易混字符，避免线下口述或手抄出错。256 能被 32 整除，取模不产生偏置。
const pickupCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// pickupWindow 是自提有效期。与 docs/api_spec.md §6.3 的示例（下单后 7 天）一致。
const pickupWindow = 7 * 24 * time.Hour

// 兑换事务内部使用的哨兵错误；handler 在事务返回后据此映射为 409，
// 事务本身在返回错误时由 GORM 回滚，余额/库存/流水三者都不会留下部分写入。
var (
	errInsufficientPoints = errors.New("insufficient points")
	errInsufficientStock  = errors.New("insufficient stock")
)

// MallHandler handles points mall HTTP endpoints
type MallHandler struct {
	db         *gorm.DB
	itemRepo   *repository.ExchangeItemRepository
	orderRepo  *repository.ExchangeOrderRepository
	userRepo   *repository.UserRepository
	pointsRepo *repository.PointsTransactionRepository
}

// NewMallHandler builds a MallHandler backed by real repositories.
//
// db 是必需的：兑换要以「扣积分 + 扣库存 + 写 SPEND 流水 + 建订单」为单一事务，
// 任何一个条件更新匹配 0 行都必须把整批写入一起回滚。
func NewMallHandler(
	db *gorm.DB,
	itemRepo *repository.ExchangeItemRepository,
	orderRepo *repository.ExchangeOrderRepository,
	userRepo *repository.UserRepository,
	pointsRepo *repository.PointsTransactionRepository,
) *MallHandler {
	return &MallHandler{
		db:         db,
		itemRepo:   itemRepo,
		orderRepo:  orderRepo,
		userRepo:   userRepo,
		pointsRepo: pointsRepo,
	}
}

// ListItems retrieves active exchange items for C-end users, optionally
// filtered by a second-level category (CO-2).
func (h *MallHandler) ListItems(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	categoryL2 := c.Query("category_l2")

	items, total, err := h.itemRepo.ListActive(page, pageSize, categoryL2)
	if err != nil {
		response.InternalError(c, "failed to list items")
		return
	}

	response.Paginated(c, items, total, page, pageSize)
}

// GetItemDetail retrieves a single exchange item detail
func (h *MallHandler) GetItemDetail(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "missing item ID")
		return
	}

	item, err := h.itemRepo.FindByID(id)
	if err != nil {
		response.NotFound(c, "item not found")
		return
	}

	response.Success(c, gin.H{"item": item})
}

// CreateOrder creates a new exchange order.
//
// 计价完全在服务端完成（商品单价 × 数量），请求体里没有、也不接受任何价格字段。
// 扣积分、扣库存、写 SPEND 流水、建订单在同一事务内完成；余额或库存的条件更新
// 匹配 0 行即返回哨兵错误并回滚，因此 409 响应下余额、库存、流水三者都不变。
func (h *MallHandler) CreateOrder(c *gin.Context) {
	rawUserID, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "authentication required")
		return
	}
	userID := rawUserID.(uint64)

	var req struct {
		ItemID        uint64 `json:"item_id" binding:"required"`
		Quantity      int    `json:"quantity" binding:"required,min=1"`
		PickupPointID uint64 `json:"pickup_point_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}

	item, err := h.itemRepo.FindByID(req.ItemID)
	if err != nil {
		if errors.Is(err, errcode.ErrNotFound) {
			response.NotFound(c, "item not found")
		} else {
			response.InternalError(c, "failed to load item")
		}
		return
	}
	// 下架商品不得兑换：即便客户端直接构造请求也应被服务端拒绝。
	if !item.IsActive {
		response.NotFound(c, "item not found")
		return
	}

	// 服务端计价：单价 × 数量。客户端无法影响这个数字。
	total := item.RequiredPoints * req.Quantity
	if total <= 0 {
		response.Error(c, http.StatusConflict, "item_not_redeemable")
		return
	}

	orderNo, err := buildOrderNo(userID)
	if err != nil {
		response.InternalError(c, "failed to create order")
		return
	}
	pickupCode, err := randomCode(12)
	if err != nil {
		response.InternalError(c, "failed to create order")
		return
	}
	expiry := time.Now().Add(pickupWindow)
	order := &model.ExchangeOrder{
		OrderNo:        orderNo,
		UserID:         userID,
		ItemID:         item.ID,
		Quantity:       req.Quantity,
		TotalPoints:    total,
		Status:         "PENDING",
		PickupPointID:  req.PickupPointID,
		SelfPickupCode: pickupCode,
		PickupExpiryAt: &expiry,
	}

	balanceAfter := 0
	err = h.db.Transaction(func(tx *gorm.DB) error {
		rows, err := h.userRepo.DeductPoints(tx, userID, total)
		if err != nil {
			return err
		}
		if rows == 0 {
			return errInsufficientPoints
		}
		// 事务内读取，得到的就是扣后余额，供流水 BalanceAfter 使用。
		balance, err := h.userRepo.BalanceTx(tx, userID)
		if err != nil {
			return err
		}
		balanceAfter = balance

		rows, err = h.itemRepo.DecrementStock(tx, item.ID, req.Quantity)
		if err != nil {
			return err
		}
		if rows == 0 {
			return errInsufficientStock
		}

		if err := h.orderRepo.CreateTx(tx, order); err != nil {
			return err
		}
		return h.pointsRepo.CreateTx(tx, &model.PointsTransaction{
			UserID:       userID,
			Amount:       -total,
			BalanceAfter: balanceAfter,
			Type:         "SPEND",
			SourceType:   "EXCHANGE",
			SourceID:     orderNo,
			Description:  fmt.Sprintf("兑换 %s × %d", item.Name, req.Quantity),
			Status:       "SETTLED",
		})
	})
	if err != nil {
		switch {
		case errors.Is(err, errInsufficientPoints):
			response.Error(c, http.StatusConflict, "insufficient_points")
		case errors.Is(err, errInsufficientStock):
			response.Error(c, http.StatusConflict, "insufficient_stock")
		default:
			response.InternalError(c, "failed to create order")
		}
		return
	}

	response.Created(c, gin.H{
		"order_id":         order.ID,
		"order_no":         order.OrderNo,
		"status":           order.Status,
		"self_pickup_code": order.SelfPickupCode,
		"pickup_expiry_at": order.PickupExpiryAt,
		"points_spent":     order.TotalPoints,
	})
}

// ListOrders retrieves user's exchange orders with pagination
func (h *MallHandler) ListOrders(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "authentication required")
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	orders, total, err := h.orderRepo.ListByUserID(userID.(uint64), page, pageSize)
	if err != nil {
		response.InternalError(c, "failed to list orders")
		return
	}

	response.Paginated(c, orders, total, page, pageSize)
}

// ConfirmPickup confirms pickup of an exchange order.
//
// 核销是「id + 归属 + 前置状态」的单条条件更新：
//   - 别人的订单 / 不存在的订单 → 404（两者同一响应，不泄露存在性）；
//   - 自己的订单但已 COMPLETED / CANCELLED → 409（重复核销不产生二次状态变更）；
//   - 只有 PENDING 且归属正确才会返回 200。
func (h *MallHandler) ConfirmPickup(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "missing order ID")
		return
	}

	rawUserID, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "authentication required")
		return
	}
	userID := rawUserID.(uint64)

	rows, err := h.orderRepo.CompletePendingForUser(id, userID)
	if err != nil {
		response.InternalError(c, "failed to confirm pickup")
		return
	}
	if rows == 1 {
		response.Success(c, gin.H{"order_id": id, "status": "COMPLETED"})
		return
	}

	// 0 行：需要区分「不是你的/不存在」与「状态不合法」。先查订单，
	// 但只有在 user_id 与自己一致时才谈论状态，跨账号一律 404。
	order, err := h.orderRepo.FindByID(id)
	if err != nil {
		if errors.Is(err, errcode.ErrNotFound) {
			response.NotFound(c, "order not found")
		} else {
			response.InternalError(c, "failed to confirm pickup")
		}
		return
	}
	if order.UserID != userID {
		response.NotFound(c, "order not found")
		return
	}
	response.Error(c, http.StatusConflict, "order_not_pending")
}

// GetRecoveryPoints retrieves all active recovery points
func (h *MallHandler) GetRecoveryPoints(c *gin.Context) {
	response.Success(c, gin.H{"message": "recovery points list endpoint"})
}

// GetRecentFeed retrieves recent activity feed
func (h *MallHandler) GetRecentFeed(c *gin.Context) {
	response.Success(c, gin.H{"message": "recent feed endpoint"})
}

// buildOrderNo 生成订单号。
//
// 原实现 `ORD-<UnixNano%1e6>-<userID>` 的随机成分只有约 1 毫秒，同一用户
// 在同一毫秒内下两单就会撞上 order_no 的唯一索引（下单直接 500）。这里保留
// 可读前缀，尾缀改用 6 位密码学随机字符，既不改前端展示语义，也保证并发下单
// 不冲突。
func buildOrderNo(userID uint64) (string, error) {
	suffix, err := randomCode(6)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("ORD-%d-%06d-%s", time.Now().UnixNano()%1000000000, userID, suffix), nil
}

// randomCode 用 crypto/rand 生成 n 位无歧义大写字母/数字串。
//
// 自提码的唯一性来自熵而不是自增序列：32^12 ≈ 1.15e18，并发下单相互碰撞的
// 概率可忽略。这一点很关键——用「自增 id 拼接」在并发下会生成重复码，
// 而唯一性恰恰是自提码的全部意义。
func randomCode(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	var b strings.Builder
	b.Grow(n)
	for _, v := range buf {
		b.WriteByte(pickupCodeAlphabet[int(v)%len(pickupCodeAlphabet)])
	}
	return b.String(), nil
}
