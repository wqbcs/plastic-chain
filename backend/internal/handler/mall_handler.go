package handler

import (
	"fmt"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/response"
)

// MallHandler handles points mall HTTP endpoints
type MallHandler struct {
	itemRepo  *repository.ExchangeItemRepository
	orderRepo *repository.ExchangeOrderRepository
}

// NewMallHandler builds a MallHandler backed by real repositories.
func NewMallHandler(itemRepo *repository.ExchangeItemRepository, orderRepo *repository.ExchangeOrderRepository) *MallHandler {
	return &MallHandler{itemRepo: itemRepo, orderRepo: orderRepo}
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

// CreateOrder creates a new exchange order
func (h *MallHandler) CreateOrder(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "authentication required")
		return
	}

	var req struct {
		ItemID        uint64 `json:"item_id" binding:"required"`
		Quantity      int    `json:"quantity" binding:"required,min=1"`
		PickupPointID uint64 `json:"pickup_point_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}

	// Simplified: assume the user has sufficient points (a real integration
	// would verify the balance and deduct points here).
	order := &model.ExchangeOrder{
		OrderNo:       fmt.Sprintf("ORD-%d-%06d", time.Now().UnixNano()%1000000, userID.(uint64)),
		UserID:        userID.(uint64),
		ItemID:        req.ItemID,
		Quantity:      req.Quantity,
		TotalPoints:   0,
		Status:        "PENDING",
		PickupPointID: req.PickupPointID,
	}
	if err := h.orderRepo.Create(order); err != nil {
		response.InternalError(c, "failed to create order")
		return
	}

	response.Created(c, gin.H{
		"order_id": order.ID,
		"order_no": order.OrderNo,
		"status":   order.Status,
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

// ConfirmPickup confirms pickup of an exchange order
func (h *MallHandler) ConfirmPickup(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "missing order ID")
		return
	}

	if err := h.orderRepo.UpdateStatus(id, "COMPLETED", nil); err != nil {
		response.InternalError(c, "failed to confirm pickup")
		return
	}

	response.Success(c, gin.H{"order_id": id, "message": "pickup confirmed"})
}

// GetRecoveryPoints retrieves all active recovery points
func (h *MallHandler) GetRecoveryPoints(c *gin.Context) {
	response.Success(c, gin.H{"message": "recovery points list endpoint"})
}

// GetRecentFeed retrieves recent activity feed
func (h *MallHandler) GetRecentFeed(c *gin.Context) {
	response.Success(c, gin.H{"message": "recent feed endpoint"})
}
