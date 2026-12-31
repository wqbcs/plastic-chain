package handler

import (
	"errors"
	"log"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/plastic-chain/backend/pkg/response"
)

// AdminHandler handles admin dashboard and management endpoints

// RecyclingOrderRepo defines the subset of RecyclingOrderRepository used by AdminHandler.
type RecyclingOrderRepo interface {
	CountPending() (int64, error)
	// CountByStatus 给看板的核验漏斗用：按状态分组数订单，回答「提交的塑料有多少
	// 真的进了碳账本、多少被超时/驳回漏掉」。
	CountByStatus() (map[string]int64, error)
	// CountByDataSource 给看板的口径说明用：订单里有几单是演示/测试造出来的。
	// 漏斗的分母一旦混入造数，通过率与超时率就不能再当业务指标读 ——
	// 这件事必须能被界面说清楚，而不是留给人去猜。
	CountByDataSource() (map[string]int64, error)
	// CountByStatusForSource 让漏斗能只算真实订单：状态 × 来源是两个维度，
	// 用「总数减 demo」算不出「真实订单里超时了几单」。
	CountByStatusForSource(source string) (map[string]int64, error)
	ListByStatus(status string, page, pageSize int) ([]model.RecyclingOrder, int64, error)
	// ListRecent 给看板「近期订单」表用：不分状态取最近 N 单。
	// 只取 VERIFIED 会让这张表和隔壁的核验漏斗自相矛盾（漏斗说漏了 21 单，表里看不到）。
	ListRecent(limit int) ([]model.RecyclingOrder, error)
	// ListRiskOrders 后台复核用：列出非 OK（或指定等级）的风险单，按风险分倒序。
	ListRiskOrders(level string, page, pageSize int) ([]model.RecyclingOrder, int64, error)
	// CountRiskByLevel 按风险等级分组计数，供风险概览与 SP-6 举证包风险占比。
	CountRiskByLevel() (map[string]int64, error)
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
	// LabelsByOrderIDs 给后台列表补「谁换的 / 换了什么」。列表页只显示 user_id /
	// item_id 等于把外键摊给运营看，运营还得自己去另一页对 ID。
	LabelsByOrderIDs(ids []uint64) (map[uint64]dto.ExchangeOrderLabel, error)
}

// RecoveryPointRepo defines the subset of RecoveryPointRepository used by AdminHandler.
type RecoveryPointRepo interface {
	ListActive() ([]model.RecoveryPoint, error)
	AdminList(page, pageSize int) ([]model.RecoveryPoint, int64, error)
	FindByID(id uint64) (*model.RecoveryPoint, error)
	UpdateFields(id uint64, changes map[string]interface{}) error
	CreatePoint(point *model.RecoveryPoint) error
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
	// 「近期订单」取最近 5 单（不分状态）：只取已通过的会让这张表和核验漏斗互相矛盾。
	recentOrders, _ := h.orderRepo.ListRecent(5)
	itemTotal, _ := h.exchangeItemRepo.CountAll()
	orderTotal, _ := h.exchangeOrderRepo.CountAll()
	// 核验漏斗：提交了多少、通过多少、超时/驳回漏掉多少。
	// 取失败时给 nil 而不是空 map，前端据此知道「这项没取到」而不是「全为 0」。
	statusCounts, err := h.orderRepo.CountByStatus()
	if err != nil {
		log.Printf("[admin/dashboard] CountByStatus 失败: %v", err)
	}
	// 数据来源构成：漏斗的分母里混了演示订单时，通过率与超时率都不能直接当业务指标读。
	// 实测教训（2026-12-27 库）：18 单超时全部来自一小时内的造数，真实核验能力
	// 与 32.7% 的超时率毫无关系。把构成摆出来，比让人事后去猜更可靠。
	// 注意这里不再用 `_` 吞 error：这两个统计是本次新增的口径核心，
	// 一旦 SQL 或映射出问题，唯一的外在表现就是「漏斗空了」，
	// 没有日志的话只能对着数据库重跑 SQL 猜。
	sourceCounts, err := h.orderRepo.CountByDataSource()
	if err != nil {
		log.Printf("[admin/dashboard] CountByDataSource 失败: %v", err)
	}
	// 只看真实订单的状态分布：漏斗的分母。取不到就给 nil，前端按「没取到」处理，
	// 不要退化成「把混了演示的全量当真实」—— 那正是这次要修的东西。
	realStatusCounts, err := h.orderRepo.CountByStatusForSource(model.DataSourceReal)
	if err != nil {
		log.Printf("[admin/dashboard] CountByStatusForSource(REAL) 失败: %v", err)
	}

	response.Success(c, gin.H{
		"pending_orders":    pendingCount,
		"recent_orders":     recentOrders,
		"total_users":       snapshot.TotalUsers,
		"total_recycled_kg": snapshot.TotalRecycledKg,
		"month_recycled_kg": snapshot.MonthRecycledKg,
		"month_label":       snapshot.MonthLabel,
		"month_series":      snapshot.MonthSeries,
		// month_series 里的 0 有两种含义：真的零回收，和平台还没开始。
		// 把起点月份一起给出去，前端才能把这两种情况在图上说清楚。
		"series_started_month": snapshot.SeriesStartedMonth,
		// 被挡在业务口径之外的已核验演示/测试单量。KPI 与漏斗都只算真实订单，
		// 这两个字段让「数字变小」有解释，而不是让人怀疑取数坏了。
		"excluded_demo_orders":    snapshot.ExcludedDemoOrders,
		"excluded_demo_kg":        snapshot.ExcludedDemoKg,
		"excluded_demo_carbon_kg": snapshot.ExcludedDemoCarbon,
		"total_carbon_kg":         snapshot.TotalCarbonKg,
		"active_points":           snapshot.ActivePoints,
		"today_orders":            snapshot.TodayOrders,
		"points_circulated":       snapshot.PointsCirculated,
		"recovery_points":         snapshot.RecoveryPoints,
		"item_total":              itemTotal,
		"order_total":             orderTotal,
		// 键是 recycling_orders 的原始状态码（PENDING_VERIFY/VERIFIED/REJECTED/EXPIRED），
		// 中文文案由前端 utils/orderStatus 统一映射 —— 同一套枚举不在两端各写一遍。
		"order_status_counts": statusCounts,
		// 键是 REAL / DEMO / TEST。前端据此在漏斗旁标注「其中 N 单为演示数据」，
		// 而不是把演示数据静默算进业务指标。
		"order_source_counts": sourceCounts,
		// 只算真实订单的状态分布 —— 核验漏斗的口径。混入演示数据的漏斗会让人
		// 去优化一个并不存在的流程问题（实测：全量口径下超时率 32.7%，
		// 真实订单口径下是另一回事，而这批"超时"其实来自一次造数）。
		"real_order_status_counts": realStatusCounts,
	})
}

// ListRecoveryPoints retrieves all active recovery points for admin
// ListRecoveryPoints 管理端列出回收点。
//
// 这里**必须**列全部状态，而不是只列 ACTIVE：停用的点位一旦从列表里消失，
// 管理员就再也看不到它，也就没法把它启用回来 —— 一个只有「停用」没有「恢复」的
// 开关等于不可逆删除。C 端可见性由 /recovery-points/near 的 ACTIVE 过滤负责，
// 那一条不该由管理端列表兼任。
func (h *AdminHandler) ListRecoveryPoints(c *gin.Context) {
	points, total, err := h.recoveryRepo.AdminList(1, 500)
	if err != nil {
		response.InternalError(c, "failed to list recovery points")
		return
	}

	response.Success(c, gin.H{"recovery_points": points, "total": total})
}

// UpdateRecoveryPointStatus 停用 / 恢复一个回收点。
//
//	PUT /api/v1/admin/recovery-points/:id/status  { "status": "ACTIVE" | "INACTIVE" }
//
// 只改 status 一列：停用不删除任何历史订单、不动库存、不解除核验员绑定。
// 停用的语义是「C 端不再把它当作可投递的目的地」，配额与碳账都不受影响，
// 因此恢复必须是零成本的反向操作。
func (h *AdminHandler) UpdateRecoveryPointStatus(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "invalid recovery point id")
		return
	}
	var req struct {
		Status string `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "status is required")
		return
	}
	status := strings.ToUpper(strings.TrimSpace(req.Status))
	if status != "ACTIVE" && status != "INACTIVE" {
		response.BadRequest(c, "status 只能是 ACTIVE 或 INACTIVE")
		return
	}
	if _, ferr := h.recoveryRepo.FindByID(id); ferr != nil {
		if errors.Is(ferr, errcode.ErrNotFound) {
			response.NotFound(c, "回收点不存在")
			return
		}
		response.InternalError(c, "failed to load recovery point")
		return
	}
	if uerr := h.recoveryRepo.UpdateFields(id, map[string]interface{}{"status": status}); uerr != nil {
		response.InternalError(c, "failed to update recovery point status")
		return
	}
	response.Success(c, gin.H{"id": id, "status": status})
}

// CreateRecoveryPoint 管理端补录一个真实回收点。
//
// 为什么需要它：/recovery-points 改成真实实现后，空库就是空列表，C 端只能看到
// 「暂无点位」。没有创建入口的话，「真实点位」永远进不来，等于把桩换成了空表。
//
// 校验按「能不能作为真实物理点位展示」的最低要求来：
//   - 名称/地址非空且有最小长度（1 个字的点位无法在线下被辨认）；
//   - 经纬度必须是非 0 的有效值（0,0 在几内亚湾，拿它当「没填」会让距离排序失真）；
//   - status 只接受 ACTIVE / INACTIVE，避免写入前端不认识的枚举。
func (h *AdminHandler) CreateRecoveryPoint(c *gin.Context) {
	var req struct {
		Name             string  `json:"name" binding:"required"`
		Address          string  `json:"address" binding:"required"`
		Lat              float64 `json:"lat"`
		Lng              float64 `json:"lng"`
		ManagerUserID    uint64  `json:"manager_user_id"`
		ContactPhone     string  `json:"contact_phone"`
		OpeningHours     string  `json:"opening_hours"`
		CapacityPerDayKg float64 `json:"capacity_per_day_kg"`
		ProvinceCode     string  `json:"province_code"`
		Province         string  `json:"province"`
		City             string  `json:"city"`
		SceneType        string  `json:"scene_type"`
		UrbanRural       string  `json:"urban_rural"`
		Status           string  `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "name and address are required")
		return
	}

	name := strings.TrimSpace(req.Name)
	address := strings.TrimSpace(req.Address)
	if len([]rune(name)) < 2 || len([]rune(address)) < 4 {
		response.BadRequest(c, "name 至少 2 个字符、address 至少 4 个字符，否则无法作为真实点位展示")
		return
	}
	if req.Lat == 0 || req.Lng == 0 || req.Lat < -90 || req.Lat > 90 || req.Lng < -180 || req.Lng > 180 {
		response.BadRequest(c, "lat/lng 必须是有效经纬度（非 0），请填写点位实际坐标")
		return
	}

	status := strings.ToUpper(strings.TrimSpace(req.Status))
	if status == "" {
		status = "ACTIVE"
	}
	if status != "ACTIVE" && status != "INACTIVE" {
		response.BadRequest(c, "status 只能是 ACTIVE 或 INACTIVE")
		return
	}
	capacity := req.CapacityPerDayKg
	if capacity <= 0 {
		capacity = 100
	}
	opening := strings.TrimSpace(req.OpeningHours)
	if opening == "" {
		opening = "08:00-20:00"
	}

	point := &model.RecoveryPoint{
		Name:             name,
		Address:          address,
		Lat:              req.Lat,
		Lng:              req.Lng,
		ManagerUserID:    req.ManagerUserID,
		ContactPhone:     strings.TrimSpace(req.ContactPhone),
		OpeningHours:     opening,
		Status:           status,
		CapacityPerDayKg: capacity,
		ProvinceCode:     req.ProvinceCode,
		Province:         req.Province,
		City:             req.City,
		SceneType:        req.SceneType,
		UrbanRural:       req.UrbanRural,
	}
	if err := h.recoveryRepo.CreatePoint(point); err != nil {
		response.InternalError(c, "failed to create recovery point")
		return
	}
	response.Created(c, gin.H{"recovery_point": point})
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

// parseSupplyType 校验 admin 提交的供给类型，并统一成大写枚举。
//
// 本阶段只放行 PARTNER_PICKUP / VIRTUAL：SELF_OP（自营实物）需要采购与成本
// 台账，尚未落地；若允许创建，商城会出现「有价无货/无成本」的商品。
func parseSupplyType(raw string) (string, string) {
	value := strings.ToUpper(strings.TrimSpace(raw))
	switch value {
	case model.SupplyTypePartnerPickup, model.SupplyTypeVirtual:
		return value, ""
	case model.SupplyTypeSelfOp:
		return "", "supply_type SELF_OP is disabled until procurement and cost ledger are ready"
	case "":
		return "", "supply_type is required (PARTNER_PICKUP or VIRTUAL)"
	default:
		return "", "supply_type must be PARTNER_PICKUP or VIRTUAL"
	}
}

// CreateItem creates a new exchange item
func (h *AdminHandler) CreateItem(c *gin.Context) {
	var req struct {
		Name           string `json:"name" binding:"required"`
		RequiredPoints int    `json:"required_points" binding:"required"`
		StockQuantity  int    `json:"stock_quantity" binding:"required"`
		SupplyType     string `json:"supply_type"`
		Category       string `json:"category"`
		// CategoryL2 / Material 是 C 端会读的字段：二级类目参与 CO-2 筛选与详情展示，
		// Material 决定「没有商品图时」的占位文案。后台建商品时不给这两个字段，
		// 后台建出来的商品就永远缺一级筛选依据、占位标签只能退化成商品名前 6 字。
		CategoryL2  string `json:"category_l2"`
		Material    string `json:"material"`
		Description string `json:"description"`
		ImageURL    string `json:"image_url"`
		SortOrder   int    `json:"sort_order"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}

	supplyType, errMsg := parseSupplyType(req.SupplyType)
	if errMsg != "" {
		response.BadRequest(c, errMsg)
		return
	}

	item := &model.ExchangeItem{
		Name:           req.Name,
		RequiredPoints: req.RequiredPoints,
		StockQuantity:  req.StockQuantity,
		SupplyType:     supplyType,
		Category:       req.Category,
		CategoryL2:     req.CategoryL2,
		Description:    req.Description,
		ImageURL:       req.ImageURL,
		IsActive:       true,
		SortOrder:      req.SortOrder,
	}
	// Material 在库里有默认值（'95%回收塑料+5%硅胶'）；管理员没填时不要显式写空串，
	// 否则占位文案会拿到一个空字符串，界面上那块标签就白了。
	if req.Material != "" {
		item.Material = req.Material
	}
	if err := h.exchangeItemRepo.Create(item); err != nil {
		response.InternalError(c, "failed to create item")
		return
	}

	// Create 走的是内存对象，不会触发 AfterFind，这里显式补齐派生字段，
	// 保证创建响应与后续查询响应口径一致。
	item.StockStatus = model.DeriveStockStatus(item.StockQuantity)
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

	// 更新路径同样要拦住 supply_type 绕过：否则先按 PARTNER_PICKUP 建商品，
	// 再 PATCH 成 SELF_OP，前面的创建校验就形同虚设。
	if raw, ok := req["supply_type"]; ok {
		value, isString := raw.(string)
		if !isString {
			response.BadRequest(c, "supply_type must be PARTNER_PICKUP or VIRTUAL")
			return
		}
		supplyType, errMsg := parseSupplyType(value)
		if errMsg != "" {
			response.BadRequest(c, errMsg)
			return
		}
		req["supply_type"] = supplyType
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

	ids := make([]uint64, 0, len(orders))
	for _, o := range orders {
		ids = append(ids, o.ID)
	}
	// 补昵称/商品名失败不该让整页 500：这两列是「让运营少点两次跳转」的辅助信息，
	// 订单本身的 id/状态/积分都还在。降级成空串，前端回落到「用户 #ID」。
	labels, err := h.exchangeOrderRepo.LabelsByOrderIDs(ids)
	if err != nil {
		log.Printf("admin: ListOrders labels enrich failed (degraded to ids): %v", err)
		labels = nil
	}

	views := make([]dto.AdminExchangeOrderView, 0, len(orders))
	for _, o := range orders {
		view := dto.AdminExchangeOrderView{
			ID:             o.ID,
			OrderNo:        o.OrderNo,
			UserID:         o.UserID,
			ItemID:         o.ItemID,
			Quantity:       o.Quantity,
			TotalPoints:    o.TotalPoints,
			PickupPointID:  o.PickupPointID,
			Status:         o.Status,
			SelfPickupCode: o.SelfPickupCode,
			PickupExpiryAt: o.PickupExpiryAt,
			CompletedAt:    o.CompletedAt,
			CreatedAt:      o.CreatedAt,
			UpdatedAt:      o.UpdatedAt,
		}
		if lbl, ok := labels[o.ID]; ok {
			view.UserNickname = lbl.UserNickname
			view.ItemName = lbl.ItemName
		}
		views = append(views, view)
	}

	response.Paginated(c, views, total, q.Page, q.PageSize)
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

// ListRiskOrders 后台复核风险单：GET /admin/recycling-orders/risk?level=RISK&page=1&page_size=20
// level 为空返回所有非 OK；RISK/WATCH 按等级过滤。
func (h *AdminHandler) ListRiskOrders(c *gin.Context) {
	q := dto.ParseListQuery(c)
	level := c.Query("level")
	orders, total, err := h.orderRepo.ListRiskOrders(level, q.Page, q.PageSize)
	if err != nil {
		response.InternalError(c, "failed to list risk orders")
		return
	}
	response.Paginated(c, orders, total, q.Page, q.PageSize)
}

// RiskOverview 风险概览：GET /admin/recycling-orders/risk/overview
// 返回各风险等级订单计数，供后台看板「风险单占比」与 SP-6 举证包引用。
func (h *AdminHandler) RiskOverview(c *gin.Context) {
	counts, err := h.orderRepo.CountRiskByLevel()
	if err != nil {
		response.InternalError(c, "failed to aggregate risk overview")
		return
	}
	response.Success(c, gin.H{"by_level": counts})
}
