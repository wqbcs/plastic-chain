package handler

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/plastic-chain/backend/internal/domain/points"
	"github.com/plastic-chain/backend/internal/period"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/internal/service"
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
	// errOrderNotPending 表示「归属与状态守卫的条件更新匹配 0 行」：
	// 取消事务里一旦出现就必须整笔回滚，绝不能继续回补积分/库存。
	errOrderNotPending = errors.New("order not pending")
)

// MallHandler handles points mall HTTP endpoints
type MallHandler struct {
	db           *gorm.DB
	itemRepo     *repository.ExchangeItemRepository
	orderRepo    *repository.ExchangeOrderRepository
	userRepo     *repository.UserRepository
	pointsRepo   *repository.PointsTransactionRepository
	recoveryRepo *repository.RecoveryPointRepository
	locationSvc  service.LocationService
}

// NewMallHandler builds a MallHandler backed by real repositories.
//
// db 是必需的：兑换要以「扣积分 + 扣库存 + 写 SPEND 流水 + 建订单」为单一事务，
// 任何一个条件更新匹配 0 行都必须把整批写入一起回滚。
//
// recoveryRepo/locationSvc 供「下单校验自提点是否真实存在」与「就近自提点列表」
// 使用：接口曾经是桩，前端只能靠假点位凑合；现在返回的是库内真实数据，空库就是空列表。
func NewMallHandler(
	db *gorm.DB,
	itemRepo *repository.ExchangeItemRepository,
	orderRepo *repository.ExchangeOrderRepository,
	userRepo *repository.UserRepository,
	pointsRepo *repository.PointsTransactionRepository,
	recoveryRepo *repository.RecoveryPointRepository,
	locationSvc service.LocationService,
) *MallHandler {
	return &MallHandler{
		db:           db,
		itemRepo:     itemRepo,
		orderRepo:    orderRepo,
		userRepo:     userRepo,
		pointsRepo:   pointsRepo,
		recoveryRepo: recoveryRepo,
		locationSvc:  locationSvc,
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
		PickupPointID uint64 `json:"pickup_point_id"`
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

	// 自提点是「履约属性」，不是通用必填项：按 supply_type 判定。
	//   - VIRTUAL：虚拟权益，没有实物可提，固定不需要自提点；
	//   - 其余（SELF_OP / PARTNER_PICKUP 及未知枚举）：必须有真实点位。
	// 只要客户端传了点位，无论是哪种商品，都必须校验它真实存在且处于 ACTIVE，
	// 否则就把订单挂到一个不存在的点上——这正是旧前端 {id:1} 假点位能通过的原因。
	if item.SupplyType != model.SupplyTypeVirtual && req.PickupPointID == 0 {
		response.BadRequest(c, "请先选择自提点：该商品为实物/合作点位权益，pickup_point_id 不能为空")
		return
	}
	if req.PickupPointID != 0 {
		point, perr := h.recoveryRepo.FindByID(req.PickupPointID)
		if perr != nil {
			if errors.Is(perr, errcode.ErrNotFound) {
				response.BadRequest(c, "自提点不存在，请重新选择有效的自提点")
			} else {
				response.InternalError(c, "failed to validate pickup point")
			}
			return
		}
		if point.Status != "ACTIVE" {
			response.BadRequest(c, "该自提点已停用，请重新选择其他自提点")
			return
		}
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
			SourceType:   points.SourceExchange,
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
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100 // 与后台列表口径一致，防止一次拉全表
	}

	orders, total, err := h.orderRepo.ListByUserIDEnriched(userID.(uint64), page, pageSize)
	if err != nil {
		response.InternalError(c, "failed to list orders")
		return
	}

	response.PaginatedWithMore(c, orders, total, page, pageSize)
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

// CancelOrder 取消一笔尚未核销的兑换订单，并在同一事务里回补积分与库存。
//
// 口径（v1 由产品拍定，见 docs/plans/gap-exchange-cancel-refund-2026-11-03.md）：
//   - 只按状态判定：PENDING 任意时刻都可取消，不引入时间窗与审核流；
//   - 归属与状态在同一条条件更新的 WHERE 里，0 行即失败 —— 这既是 IDOR 防线，
//     也是幂等闸门：重复取消、对已 COMPLETED/CANCELLED 的订单取消都只会拿到 0 行；
//   - 回补积分 / 回补库存 / 写 RETURN 流水与状态迁移同事务，任何一步失败整笔回滚，
//     不会出现「订单取消了但积分没退」或「积分退两次」。
func (h *MallHandler) CancelOrder(c *gin.Context) {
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

	refunded, quantity := 0, 0
	balanceAfter := 0
	refundItemName := "该商品"
	err = h.db.Transaction(func(tx *gorm.DB) error {
		// 唯一的状态闸门：必须判 RowsAffected，不能只判 err。
		rows, err := h.orderRepo.CancelPendingForUser(tx, id, userID)
		if err != nil {
			return err
		}
		if rows == 0 {
			return errOrderNotPending
		}

		// 订单字段（商品、数量、应付积分）在创建后不可变，事务内读出即可。
		var order model.ExchangeOrder
		if err := tx.First(&order, id).Error; err != nil {
			return err
		}
		refunded, quantity = order.TotalPoints, order.Quantity
		// 商品名要给退回流水用：退回行必须能自己说清「退回来的是哪件」。
		// 读不到商品（被下架/删除）就退回占位「该商品」，不让流水露出空白或 ID。
		refundItemName = "该商品"
		var refundItem model.ExchangeItem
		if err := tx.First(&refundItem, order.ItemID).Error; err == nil && refundItem.Name != "" {
			refundItemName = refundItem.Name
		}

		rows, err = h.userRepo.CreditPoints(tx, userID, refunded)
		if err != nil {
			return err
		}
		if rows == 0 {
			return errcode.ErrNotFound
		}
		balanceAfter, err = h.userRepo.BalanceTx(tx, userID)
		if err != nil {
			return err
		}

		rows, err = h.itemRepo.IncrementStock(tx, order.ItemID, quantity)
		if err != nil {
			return err
		}
		if rows == 0 {
			return errcode.ErrNotFound
		}

		// 退回行必须写清「退回来的是什么」：旧文案只有订单号，
		// 学生看到 +50 退回不知道退的是哪件，只能靠金额和上下文去猜配对。
		return h.pointsRepo.CreateTx(tx, &model.PointsTransaction{
			UserID:       userID,
			Amount:       refunded,
			BalanceAfter: balanceAfter,
			Type:         "RETURN",
			SourceType:   points.SourceExchange,
			SourceID:     order.OrderNo,
			Description:  fmt.Sprintf("退回 %s × %d（订单尾号 %s）", refundItemName, quantity, tailOfOrderNo(order.OrderNo)),
			Status:       "SETTLED",
		})
	})
	if err != nil {
		if errors.Is(err, errOrderNotPending) {
			// 0 行：区分「不是你的/不存在」404 与「状态不可取消」409，规则与核销一致。
			order, ferr := h.orderRepo.FindByID(id)
			if ferr != nil {
				if errors.Is(ferr, errcode.ErrNotFound) {
					response.NotFound(c, "order not found")
				} else {
					response.InternalError(c, "failed to cancel order")
				}
				return
			}
			if order.UserID != userID {
				response.NotFound(c, "order not found")
				return
			}
			response.Error(c, http.StatusConflict, "order_not_pending")
			return
		}
		response.InternalError(c, "failed to cancel order")
		return
	}

	response.Success(c, gin.H{
		"order_id":        id,
		"status":          "CANCELLED",
		"points_refunded": refunded,
		"balance_after":   balanceAfter,
	})
}

// GetRecoveryPoints 返回真实回收点列表（C 端自提点选择）。
//
// 两种查询口径，都基于库内 recovery_points 表，不返回任何硬编码/占位点位：
//   - 未提供 lat/lng：按名称分页列出 ACTIVE 点位；
//   - 提供 lat/lng：按 haversine 距离升序（复用 LocationService，距离在 Go 端算，
//     保持 MySQL / 纯 Go SQLite 双库可移植），并按 max_distance（米，默认 5000）过滤，
//     再对结果分页。
//
// 空库或全部停用时返回 items: [] 与 total: 0 —— 空就是空，前端据此展示
// 「暂无点位」，而不是让用户提交到一个虚构的点位上。
func (h *MallHandler) GetRecoveryPoints(c *gin.Context) {
	page := parsePositiveInt(c.DefaultQuery("page", "1"), 1)
	pageSize := parsePositiveInt(c.DefaultQuery("page_size", "20"), 20)
	if pageSize > 100 {
		pageSize = 100
	}

	latRaw, lngRaw := c.Query("lat"), c.Query("lng")
	if latRaw == "" || lngRaw == "" {
		points, total, err := h.recoveryRepo.ListActivePaged(page, pageSize)
		if err != nil {
			response.InternalError(c, "failed to list recovery points")
			return
		}
		response.Paginated(c, publicPoints(points), total, page, pageSize)
		return
	}

	lat, err1 := strconv.ParseFloat(latRaw, 64)
	lng, err2 := strconv.ParseFloat(lngRaw, 64)
	if err1 != nil || err2 != nil {
		response.BadRequest(c, "lat and lng must be numbers")
		return
	}
	maxDistanceM, _ := strconv.ParseFloat(c.DefaultQuery("max_distance", "5000"), 64)

	nearest, err := h.locationSvc.Nearest(lat, lng, 0)
	if err != nil {
		response.InternalError(c, "failed to list recovery points")
		return
	}
	filtered := make([]service.RecoveryPointWithDist, 0, len(nearest))
	for _, p := range nearest {
		// 带 max_distance 时「距离未知」一律排除：证明不了它在半径内，
		// 就不能把它算进结果（fail-closed）。不带半径时无距离也可保留。
		if maxDistanceM > 0 && (p.DistanceM == nil || *p.DistanceM > maxDistanceM) {
			continue
		}
		filtered = append(filtered, p)
	}
	response.Paginated(c, publicPointsWithDist(paginate(filtered, page, pageSize)), int64(len(filtered)), page, pageSize)
}

// parsePositiveInt 宽松解析查询参数：非法/非正数统一回退到默认值。
func parsePositiveInt(raw string, fallback int) int {
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}

// paginate 对已排序切片做内存分页（就近查询的距离排序发生在 Go 端）。
func paginate[T any](items []T, page, pageSize int) []T {
	start := (page - 1) * pageSize
	if start >= len(items) {
		return []T{}
	}
	end := start + pageSize
	if end > len(items) {
		end = len(items)
	}
	return items[start:end]
}

// GetRecentFeed 返回真实聚合的首页动态。
//
// 该接口曾长期返回 {"message":"recent feed endpoint"}，与 api_spec §11.2 承诺
// 的字段完全不符。这里按文档字段实现，且只统计已核销的回收单 / 已完成的兑换单：
// 未核销的投递不能算作"已回收"，否则就是另一种刷量。
//
// 时间窗口固定使用东八区：用户看到的"今天/本周"是本地日历语义，容器默认 UTC
// 会让每天 00:00-08:00 的投递落到"昨天"。
func (h *MallHandler) GetRecentFeed(c *gin.Context) {
	now := time.Now()
	// 「今天/本周」的日界统一由 period 包给出（业务时区东八区），不在这里手搓：
	// 后台看板、任务中心要用的是同一个「今天」，各写一份迟早差一小时。
	dayStart, _ := period.Day(now)
	weekStart, _ := period.Week(now)
	// 库内时间由各写入点用「服务器本地时区」落库（time.Now()），因此比较阈值
	// 必须换算回服务器本地时区再下发。直接拿 +08 的字符串去比会因时区后缀
	// 不同而出现「同一时刻却比不过」的假空结果。
	serverLoc := time.Now().Location()
	dayThreshold := dayStart.In(serverLoc)
	weekThreshold := weekStart.In(serverLoc)

	var todayKg float64
	row := h.db.WithContext(c.Request.Context()).Model(&model.RecyclingOrder{}).
		Where("status = ? AND verified_at >= ?", "VERIFIED", dayThreshold).
		Select("COALESCE(SUM(weight_kg), 0)").Row()
	if err := row.Scan(&todayKg); err != nil {
		response.InternalError(c, "failed to load feed")
		return
	}

	var weekCarbonKg float64
	row = h.db.WithContext(c.Request.Context()).Model(&model.RecyclingOrder{}).
		Where("status = ? AND verified_at >= ?", "VERIFIED", weekThreshold).
		Select("COALESCE(SUM(carbon_reduction_kg), 0)").Row()
	if err := row.Scan(&weekCarbonKg); err != nil {
		response.InternalError(c, "failed to load feed")
		return
	}

	// 今日按材质的投放次数：首页要把「8 条零信息差的流水」收成一行摘要
	// （今日 N 次 · PET x / HDPE y · 最近一次多久前）。摘要必须由真实聚合算出，
	// 不能拿 recent_activities 的前 10 条凑数 —— 那 10 条是跨天的最近核销，
	// 用它算「今日次数」会既少算又跨日。
	var byMaterial []struct {
		MaterialType string
		Cnt          int64
	}
	err := h.db.WithContext(c.Request.Context()).Model(&model.RecyclingOrder{}).
		Where("status = ? AND verified_at >= ?", "VERIFIED", dayThreshold).
		Select("material_type, COUNT(*) AS cnt").
		Group("material_type").
		Scan(&byMaterial).Error
	if err != nil {
		response.InternalError(c, "failed to load feed")
		return
	}
	todayByMaterial := make(map[string]int64, len(byMaterial))
	var todayCount int64
	for _, m := range byMaterial {
		todayByMaterial[m.MaterialType] = m.Cnt
		todayCount += m.Cnt
	}

	var participants int64
	err = h.db.WithContext(c.Request.Context()).Model(&model.RecyclingOrder{}).
		Where("status = ?", "VERIFIED").
		Distinct("user_id").Count(&participants).Error
	if err != nil {
		response.InternalError(c, "failed to load feed")
		return
	}

	activities, err := h.recentActivities(c.Request.Context())
	if err != nil {
		response.InternalError(c, "failed to load feed")
		return
	}

	response.Success(c, gin.H{
		"today_total_recycled_kg":       todayKg,
		"this_week_carbon_reduction_kg": weekCarbonKg,
		"total_participants":            participants,
		"today_recycled_count":          todayCount,
		"today_by_material":             todayByMaterial,
		"recent_activities":             activities,
	})
}

// feedActivity 是首页动态流的一条结构化记录。
//
// 契约原则（§i18n）：后端只回原始事实字段（事件类型、材质码、商品名、时间戳），
// 绝不在这里预合成自然语言句子。动词、材质译名、相对时间一律由前端按当前语言
// 组装——否则其它语言环境下动态行会直接泄漏后端硬编码的中文。
type feedActivity struct {
	Kind         string `json:"kind"`          // recycle | exchange
	MaterialType string `json:"material_type"` // 原始材质码（recycle 事件）
	ItemName     string `json:"item_name"`     // 商品名（exchange 事件；查不到为空串）
	Anonymous    bool   `json:"anonymous"`
	ActedAt      string `json:"acted_at"` // RFC3339 时间戳
}

type timedActivity struct {
	at       time.Time
	activity feedActivity
}

func (h *MallHandler) recentActivities(ctx context.Context) ([]feedActivity, error) {
	// 两类活动各取最近 8 条，合并排序后截断 10 条，避免为"动态"做全表扫描。
	orders := make([]model.RecyclingOrder, 0, 8)
	err := h.db.WithContext(ctx).
		Where("status = ?", "VERIFIED").
		Order("verified_at DESC").
		Limit(8).
		Find(&orders).Error
	if err != nil {
		return nil, err
	}

	exchanges := make([]model.ExchangeOrder, 0, 8)
	err = h.db.WithContext(ctx).
		Where("status = ?", "COMPLETED").
		Order("completed_at DESC").
		Limit(8).
		Find(&exchanges).Error
	if err != nil {
		return nil, err
	}

	merged := make([]timedActivity, 0, len(orders)+len(exchanges))
	for _, o := range orders {
		at := o.CreatedAt
		if o.VerifiedAt != nil {
			at = *o.VerifiedAt
		}
		merged = append(merged, timedActivity{
			at: at,
			activity: feedActivity{
				Kind:         "recycle",
				MaterialType: strings.ToUpper(strings.TrimSpace(o.MaterialType)),
				Anonymous:    true,
				ActedAt:      at.Format(time.RFC3339),
			},
		})
	}
	for _, o := range exchanges {
		at := o.CreatedAt
		if o.CompletedAt != nil {
			at = *o.CompletedAt
		}
		name := ""
		if item, ierr := h.itemRepo.FindByID(o.ItemID); ierr == nil && item != nil && item.Name != "" {
			name = item.Name
		}
		merged = append(merged, timedActivity{
			at: at,
			activity: feedActivity{
				Kind:      "exchange",
				ItemName:  name,
				Anonymous: true,
				ActedAt:   at.Format(time.RFC3339),
			},
		})
	}

	sort.Slice(merged, func(i, j int) bool { return merged[i].at.After(merged[j].at) })
	if len(merged) > 10 {
		merged = merged[:10]
	}
	out := make([]feedActivity, 0, len(merged))
	for _, m := range merged {
		out = append(out, m.activity)
	}
	return out, nil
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
// tailOfOrderNo 取订单号尾号：ORD-460005600-000068-WQP4EF → WQP4EF。
// 流水副标题里印全串既占两行、又没人读得懂，尾号够定位一笔订单。
func tailOfOrderNo(orderNo string) string {
	if orderNo == "" {
		return ""
	}
	if i := strings.LastIndex(orderNo, "-"); i >= 0 && i < len(orderNo)-1 {
		return orderNo[i+1:]
	}
	return orderNo
}
