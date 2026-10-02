package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/response"
)

// AdminHandler handles admin dashboard and management endpoints

// RecyclingOrderRepo defines the subset of RecyclingOrderRepository used by AdminHandler.
type RecyclingOrderRepo interface {
	CountPending() (int64, error)
	ListByStatus(status string, page, pageSize int) ([]model.RecyclingOrder, int64, error)
}

// ExchangeItemRepo defines the subset of ExchangeItemRepository used by AdminHandler.
type ExchangeItemRepo interface {
	ListAdminFilter(q dto.ListQuery) ([]model.ExchangeItem, int64, error)
	Create(item *model.ExchangeItem) error
	Update(id uint64, changes map[string]interface{}) error
	Delete(id uint64) error
	FindByID(id uint64) (*model.ExchangeItem, error)
	CountAll() (int64, error)
}

// ExchangeOrderRepo defines the subset of ExchangeOrderRepository used by AdminHandler.
type ExchangeOrderRepo interface {
	ListAllFilter(q dto.ListQuery) ([]model.ExchangeOrder, int64, error)
	CountAll() (int64, error)
}

// RecoveryPointRepo defines the subset of RecoveryPointRepository used by AdminHandler.
type RecoveryPointRepo interface {
	ListActive() ([]model.RecoveryPoint, error)
}

// SysConfigRepo defines the subset of SysConfigRepository used by AdminHandler.
type SysConfigRepo interface {
	ListAll() ([]model.SysConfig, error)
	UpdateByKey(key, value string) error
}

// DashboardSvc defines the subset of service.DashboardService used by AdminHandler.
type DashboardSvc interface {
	BuildSnapshot() (*service.DashboardSnapshot, error)
}

type AdminHandler struct {
	orderRepo         RecyclingOrderRepo
	exchangeItemRepo  ExchangeItemRepo
	exchangeOrderRepo ExchangeOrderRepo
	recoveryRepo      RecoveryPointRepo
	sysConfigRepo     SysConfigRepo
	dashboardSvc      DashboardSvc
}

// NewAdminHandler builds an AdminHandler backed by real repositories.
func NewAdminHandler(
	orderRepo RecyclingOrderRepo,
	itemRepo ExchangeItemRepo,
	orderExchRepo ExchangeOrderRepo,
	recoveryRepo RecoveryPointRepo,
	sysConfigRepo SysConfigRepo,
	dashboardSvc DashboardSvc,
) *AdminHandler {
	return &AdminHandler{
		orderRepo:         orderRepo,
		exchangeItemRepo:  itemRepo,
		exchangeOrderRepo: orderExchRepo,
		recoveryRepo:      recoveryRepo,
		sysConfigRepo:     sysConfigRepo,
		dashboardSvc:      dashboardSvc,
	}
}

// GetDashboard retrieves admin dashboard statistics. It delegates the heavy
// platform-wide aggregation to the DashboardService snapshot and enriches the
// payload with a few admin-specific counts (pending orders, exchange items and
// exchange orders) so the frontend can render a single-call overview.
func (h *AdminHandler) GetDashboard(c *gin.Context) {
	snapshot, err := h.dashboardSvc.BuildSnapshot()
	if err != nil {
		response.InternalError(c, "failed to build dashboard snapshot")
		return
	}

	pendingCount, _ := h.orderRepo.CountPending()
	recentOrders, _, _ := h.orderRepo.ListByStatus("VERIFIED", 1, 5)
	itemTotal, _ := h.exchangeItemRepo.CountAll()
	orderTotal, _ := h.exchangeOrderRepo.CountAll()

	response.Success(c, gin.H{
		"pending_orders":    pendingCount,
		"recent_orders":     recentOrders,
		"total_users":       snapshot.TotalUsers,
		"total_recycled_kg": snapshot.TotalRecycledKg,
		"total_carbon_kg":   snapshot.TotalCarbonKg,
		"active_points":     snapshot.ActivePoints,
		"today_orders":      snapshot.TodayOrders,
		"points_circulated": snapshot.PointsCirculated,
		"recovery_points":   snapshot.RecoveryPoints,
		"item_total":        itemTotal,
		"order_total":       orderTotal,
	})
}

// ListRecoveryPoints retrieves all active recovery points for admin
func (h *AdminHandler) ListRecoveryPoints(c *gin.Context) {
	points, err := h.recoveryRepo.ListActive()
	if err != nil {
		response.InternalError(c, "failed to list recovery points")
		return
	}

	response.Success(c, gin.H{"recovery_points": points, "total": len(points)})
}

// ListConfigs retrieves all system configurations
func (h *AdminHandler) ListConfigs(c *gin.Context) {
	configs, err := h.sysConfigRepo.ListAll()
	if err != nil {
		response.InternalError(c, "failed to list configs")
		return
	}

	response.Success(c, gin.H{"configs": configs})
}

// UpdateConfig updates a system configuration value
func (h *AdminHandler) UpdateConfig(c *gin.Context) {
	key := c.Param("key")

	var req struct {
		Value string `json:"value" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "missing value")
		return
	}

	if err := h.sysConfigRepo.UpdateByKey(key, req.Value); err != nil {
		response.InternalError(c, "failed to update config")
		return
	}

	response.Success(c, gin.H{"key": key, "value": req.Value})
}

// ListAdminItems retrieves all exchange items for admin management with
// server-side search/sort/pagination (including the is_active filter).
func (h *AdminHandler) ListAdminItems(c *gin.Context) {
	q := dto.ParseListQuery(c)

	items, total, err := h.exchangeItemRepo.ListAdminFilter(q)
	if err != nil {
		response.InternalError(c, "failed to list items")
		return
	}

	response.Paginated(c, items, total, q.Page, q.PageSize)
}

// CreateItem creates a new exchange item
func (h *AdminHandler) CreateItem(c *gin.Context) {
	var req struct {
		Name           string `json:"name" binding:"required"`
		RequiredPoints int    `json:"required_points" binding:"required"`
		StockQuantity  int    `json:"stock_quantity" binding:"required"`
		Category       string `json:"category"`
		Description    string `json:"description"`
		ImageURL       string `json:"image_url"`
		SortOrder      int    `json:"sort_order"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}

	item := &model.ExchangeItem{
		Name:           req.Name,
		RequiredPoints: req.RequiredPoints,
		StockQuantity:  req.StockQuantity,
		Category:       req.Category,
		Description:    req.Description,
		ImageURL:       req.ImageURL,
		IsActive:       true,
		SortOrder:      req.SortOrder,
	}
	if err := h.exchangeItemRepo.Create(item); err != nil {
		response.InternalError(c, "failed to create item")
		return
	}

	response.Created(c, gin.H{"item": item})
}

// UpdateItem updates an existing exchange item
func (h *AdminHandler) UpdateItem(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "missing item ID")
		return
	}

	var req map[string]interface{}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}

	if err := h.exchangeItemRepo.Update(id, req); err != nil {
		response.InternalError(c, "failed to update item")
		return
	}

	item, err := h.exchangeItemRepo.FindByID(id)
	if err != nil {
		response.NotFound(c, "item not found")
		return
	}

	response.Success(c, gin.H{"item": item})
}

// DeleteItem deletes (soft) an exchange item
func (h *AdminHandler) DeleteItem(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "missing item ID")
		return
	}

	if err := h.exchangeItemRepo.Delete(id); err != nil {
		response.InternalError(c, "failed to delete item")
		return
	}

	response.Success(c, gin.H{"item_id": id, "message": "item deleted"})
}

// ListOrders retrieves all exchange orders for admin view with server-side
// search/sort/pagination.
func (h *AdminHandler) ListOrders(c *gin.Context) {
	q := dto.ParseListQuery(c)

	orders, total, err := h.exchangeOrderRepo.ListAllFilter(q)
	if err != nil {
		response.InternalError(c, "failed to list orders")
		return
	}

	response.Paginated(c, orders, total, q.Page, q.PageSize)
}

// ListRecyclingOrders retrieves recycling orders for admin review, optionally
// filtered by status (e.g. PENDING_VERIFY for the verification review view).
//
//	GET /api/v1/admin/recycling-orders?status=PENDING_VERIFY&page=1&page_size=20
func (h *AdminHandler) ListRecyclingOrders(c *gin.Context) {
	q := dto.ParseListQuery(c)
	status := c.Query("status")
	orders, total, err := h.orderRepo.ListByStatus(status, q.Page, q.PageSize)
	if err != nil {
		response.InternalError(c, "failed to list recycling orders")
		return
	}
	response.Paginated(c, orders, total, q.Page, q.PageSize)
}
