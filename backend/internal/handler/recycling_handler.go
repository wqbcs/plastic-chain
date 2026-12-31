package handler

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/domain/engagement"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/plastic-chain/backend/pkg/response"
)

// RecyclingHandler handles recycling-related HTTP endpoints
type RecyclingHandler struct {
	recyclingService service.RecyclingService
}

func NewRecyclingHandler(recyclingService service.RecyclingService) *RecyclingHandler {
	return &RecyclingHandler{recyclingService: recyclingService}
}

// Recognize sends image to AI service for material recognition
func (h *RecyclingHandler) Recognize(c *gin.Context) {
	userID, _ := c.Get("user_id")

	var req struct {
		ImageBase64 string `json:"image_base64" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "missing image")
		return
	}

	materialType, confidence, err := h.recyclingService.Recognize(userID.(uint64), req.ImageBase64)
	if err != nil {
		response.InternalError(c, fmt.Sprintf("recognition failed: %v", err))
		return
	}

	response.Success(c, gin.H{
		"material_type": materialType,
		"confidence":    confidence,
		"message":       "recognition successful",
	})
}

// UploadImage handles image upload before recognition
func (h *RecyclingHandler) UploadImage(c *gin.Context) {
	file, err := c.FormFile("image")
	if err != nil {
		response.BadRequest(c, "missing image file")
		return
	}

	response.Success(c, gin.H{"message": "image uploaded", "filename": file.Filename})
}

// SubmitOrder creates a new recycling order
func (h *RecyclingHandler) SubmitOrder(c *gin.Context) {
	userID, _ := c.Get("user_id")

	var req struct {
		MaterialType string  `json:"material_type" binding:"required"`
		EstWeightKg  float64 `json:"est_weight_kg" binding:"required,gt=0"`
		OriginLat    float64 `json:"origin_lat"`
		OriginLng    float64 `json:"origin_lng"`
		// RecoveryPointID 是「用户在附近回收点页已经选定的点位」。可选：不带时
		// 仍按 origin 派单；带时服务端复核它此刻是否还收得动，通过就照办——
		// 否则用户在 A 点门口交料、单子却被排到 B 点，A 点队列里看不到这单。
		RecoveryPointID uint64 `json:"recovery_point_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}

	order, err := h.recyclingService.SubmitOrder(userID.(uint64), model.RecyclingOrderCreateRequest{
		MaterialType:    req.MaterialType,
		WeightKg:        req.EstWeightKg,
		OriginLat:       req.OriginLat,
		OriginLng:       req.OriginLng,
		RecoveryPointID: req.RecoveryPointID,
	})
	if err != nil {
		// 无可用回收点：明确业务错误 4013（前端展示「附近暂无可接收点」）。
		if errors.Is(err, errcode.ErrNoAvailableRecoveryPoint) {
			writeErrcode(c, errcode.NoAvailableRecoveryPoint)
			return
		}
		if errors.Is(err, errcode.ErrInvalidParam) {
			response.BadRequest(c, "invalid weight or material")
			return
		}
		response.InternalError(c, fmt.Sprintf("failed to submit order: %v", err))
		return
	}

	// 组装派单结果（首位点 + Top-3 候选），供 C 端展示。
	dispatch := gin.H{"assigned_point_id": order.RecoveryPointID}
	if task, cands, derr := h.recyclingService.GetDispatchResult(order.ID); derr == nil && task != nil {
		dispatch["assigned_point_id"] = task.AssignedPointID
		dispatch["distance_m"] = task.AssignedDistanceM
		dispatch["saved_carbon_kg"] = task.SavedCarbonKg
		dispatch["candidates"] = cands
	}

	// F2 / P1-4: the <1.2s positive-feedback ack. At the deposit moment the C-end
	// shows the optimistic estimate (estimate_points + carbon_reduction_kg)
	// instead of a blank "awaiting verification" spinner — the single biggest
	// churn cause per the recycling-engagement literature. The calibrated
	// verified number + disclosed delta lands on the verify_pass response.
	body := gin.H{
		"order_id":          order.ID,
		"verification_code": order.VerifyCode,
		"carbon_score":      order.CarbonScore,
		"status":            order.Status,
		"dispatch":          dispatch,
	}
	if fb, ferr := h.recyclingService.BuildInstantFeedback(engagement.StatusPending, order, 0); ferr == nil {
		body["instant_feedback"] = fb
	}

	response.Created(c, body)
}

// ListOrders retrieves user's recycling orders with pagination
func (h *RecyclingHandler) ListOrders(c *gin.Context) {
	userID, _ := c.Get("user_id")

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	orders, total, err := h.recyclingService.GetUserOrders(userID.(uint64), page, pageSize)
	if err != nil {
		response.InternalError(c, "failed to list orders")
		return
	}

	response.Paginated(c, orders, total, page, pageSize)
}

// GetCarbonAccount retrieves user's carbon account
func (h *RecyclingHandler) GetCarbonAccount(c *gin.Context) {
	userID, _ := c.Get("user_id")

	account, err := h.recyclingService.GetCarbonAccount(userID.(uint64))
	if err != nil {
		response.NotFound(c, "carbon account not found")
		return
	}

	response.Success(c, gin.H{"account": account})
}

// PersonalImpact returns the caller's F5 personal-impact panel: the user's own
// carbon account + verified recycling as a relatable, shareable impact picture
// (equivalences + streak + share tagline). Nil-safe — an empty account or a
// missing equivalence table still returns a valid, honest panel.
//
//	GET /api/v1/carbon-accounts/me/impact
func (h *RecyclingHandler) PersonalImpact(c *gin.Context) {
	userID, _ := c.Get("user_id")
	uid, ok := userID.(uint64)
	if !ok || uid == 0 {
		response.Unauthorized(c, "unauthorized")
		return
	}
	view, err := h.recyclingService.GetPersonalImpact(uid)
	if err != nil {
		response.InternalError(c, "impact panel unavailable")
		return
	}
	response.Success(c, view)
}

// SubmitReturn handles product return submission
func (h *RecyclingHandler) SubmitReturn(c *gin.Context) {
	userID, _ := c.Get("user_id")

	var req struct {
		OrderID uint64 `json:"order_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "missing order_id")
		return
	}

	if err := h.recyclingService.SubmitReturn(userID.(uint64), req.OrderID); err != nil {
		response.InternalError(c, "submit return failed")
		return
	}

	response.Success(c, gin.H{"message": "return submitted successfully"})
}

// VerifyDelivery handles M-end delivery verification (FE-1 state machine).
//
//	POST /api/v1/m/verify-delivery  { "verification_code": "...", "point_id": 4 }
//
// point_id 可选：管一个点的核验员不用传，后端按绑定推断。管多个点的核验员
// 必须传，否则未归属单核销后库存无处可记（见 service.VerifyOrder 的注释）。
func (h *RecyclingHandler) VerifyDelivery(c *gin.Context) {
	var req struct {
		VerificationCode string `json:"verification_code" binding:"required"`
		PointID          uint64 `json:"point_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "missing verification code")
		return
	}
	verifierID, _ := c.Get("m_admin_id")
	vid, _ := verifierID.(uint64)

	result, err := h.recyclingService.VerifyOrder(req.VerificationCode, vid, req.PointID)
	if err != nil {
		h.handleVerifyError(c, err)
		return
	}
	// F2 / P1-4 second beat: the verified, calibrated ack. points_awarded is
	// the actual credit; the delta from the optimistic estimate is disclosed
	// (anti-greenwashing) so "promised N, delivered M" is explicit.
	//
	// stock_counted 一并返回：核验成功但料没记进任何点位库存时，M 端必须
	// 说出来，否则「核验成功」等于替一次静默丢账背书。
	verifyBody := gin.H{
		"status":              result.Order.Status,
		"points":              result.PointsAwarded,
		"order_id":            result.Order.ID,
		"stock_counted":       result.StockCounted,
		"attributed_point_id": result.AttributedPointID,
	}
	if fb, ferr := h.recyclingService.BuildInstantFeedback(engagement.StatusVerified, result.Order, result.PointsAwarded); ferr == nil {
		verifyBody["instant_feedback"] = fb
	}
	response.Success(c, verifyBody)
}

// RenewVerifyCode re-issues the caller's own pending verification code.
//
//	POST /api/v1/recycling-orders/:id/renew-code
//
// 为什么需要这个端点：核销码只有 10 分钟有效期，而用户从宿舍走到回收点、
// 排队、掏袋子，常常就超过 10 分钟了。没有续期路径的话，这些订单会永久卡在
// PENDING_VERIFY —— 用户手里那袋塑料已经交出去了，但系统里没有任何办法把它变成积分。
func (h *RecyclingHandler) RenewVerifyCode(c *gin.Context) {
	userID, _ := c.Get("user_id")
	uid, _ := userID.(uint64)

	orderID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || orderID == 0 {
		response.BadRequest(c, "invalid order id")
		return
	}

	order, err := h.recyclingService.RenewVerifyCode(uid, orderID)
	switch {
	case errors.Is(err, errcode.ErrNotFound):
		response.NotFound(c, "order not found")
		return
	case errors.Is(err, errcode.ErrForbiddenAccess):
		c.JSON(http.StatusForbidden, gin.H{"code": 403, "message": "this order belongs to another user"})
		return
	case errors.Is(err, errcode.ErrOrderAlreadyVerified):
		c.JSON(http.StatusConflict, gin.H{"code": 409, "message": "order is no longer pending verification"})
		return
	case err != nil:
		response.InternalError(c, "failed to renew verification code")
		return
	}

	response.Success(c, gin.H{
		"id":                     order.ID,
		"status":                 order.Status,
		"verify_code":            order.VerifyCode,
		"verify_code_expires_at": order.VerifyCodeExpiresAt,
	})
}

// RejectOrder flips a pending order to REJECTED with an operator reason (FE-1).
//
//	POST /api/v1/m/reject  { "verification_code": "...", "reason": "...", "reason_code": "MATERIAL_MISMATCH" }
func (h *RecyclingHandler) RejectOrder(c *gin.Context) {
	var req struct {
		VerificationCode string `json:"verification_code" binding:"required"`
		Reason           string `json:"reason"`
		ReasonCode       string `json:"reason_code"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "missing verification_code")
		return
	}
	// 理由码须落在 FE-10 四类枚举内；空码兼容老调用，非法码直接拒。
	if req.ReasonCode != "" && !model.IsAppealReason(req.ReasonCode) {
		response.BadRequest(c, "invalid reason_code")
		return
	}
	if err := h.recyclingService.RejectOrder(req.VerificationCode, req.Reason, req.ReasonCode); err != nil {
		if errors.Is(err, errcode.ErrVerifyCodeInvalid) {
			writeErrcode(c, errcode.VerifyCodeInvalid)
			return
		}
		response.InternalError(c, "reject failed")
		return
	}
	response.Success(c, gin.H{"status": "REJECTED"})
}

// pendingOrderView is what an on-site recycler may see about a waiting order.
//
// 刻意不返回完整核销码：码是取积分的凭证，列表里明文滚动展示等于把凭证挂在
// 公共屏上。核销只需要「尾号对照」——用户报 6 位，回收员看后 3 位是否吻合。
// 同一页出现同尾号时置 ambiguous，前端提示「请让用户报完整码」。
type pendingOrderView struct {
	ID             uint64  `json:"id"`
	MaterialType   string  `json:"material_type"`
	WeightKg       float64 `json:"weight_kg"`
	PendingPoints  int     `json:"pending_points"`
	Status         string  `json:"status"`
	VerifyCodeTail string  `json:"verify_code_tail"`
	TailAmbiguous  bool    `json:"tail_ambiguous"`
	// Unassigned 表示用户提交时没选点位（recovery_point_id = 0）。这类单此刻只有
	// 「本点位能结清」的语义，真正的归属要等扫码签收那一刻才确定。前端必须说清楚，
	// 否则回收员会以为这张单是别人点位的，从而拒收一袋真料。
	Unassigned bool `json:"unassigned"`
	// MaterialSource 说明这单的材质是谁认定的：
	//   "AI"      —— 订单带 ai_confidence，材质经过识别证据；
	//   "CLAIMED" —— 用户手动选择（识别不可用时的兜底），没有任何自动核对。
	// 现场据此决定要不要加验：把「用户说这是 PET」当成「系统认定 PET」，
	// 是核验环节最容易放过去的一类误判。
	MaterialSource string    `json:"material_source"`
	ExpiresAt      time.Time `json:"verify_code_expires_at"`
	Expired        bool      `json:"expired"`
	CreatedAt      time.Time `json:"created_at"`
}

// materialSourceOf labels who asserted the material type on an order. It exists
// so the on-site recycler can tell "the system recognised PET" apart from
// "the user tapped PET" — the second one deserves a closer look at the bag.
func materialSourceOf(aiConfidence *float64) string {
	if aiConfidence != nil {
		return "AI"
	}
	return "CLAIMED"
}

// GetPendingOrders returns the caller's point queue of PENDING_VERIFY orders.
//
//	GET /api/v1/m/pending-orders?page=1&page_size=20
//
// 为什么需要：用户手机没电、码过期、或同时有两人排队时，回收员在现场看不到
// 「这个点位到底还有几单没核销」，只能干等用户翻手机。队列把待核销的订单
// 摊开（材质/重量/尾号/剩余时间），让现场能主动对账而不是被用户的手机绑架。
func (h *RecyclingHandler) GetPendingOrders(c *gin.Context) {
	managerID, _ := c.Get("m_admin_id")
	mid, _ := managerID.(uint64)
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	orders, total, pointID, err := h.recyclingService.ListPendingForManager(mid, page, pageSize)
	if err != nil {
		if errors.Is(err, errcode.ErrForbiddenAccess) {
			writeErrcode(c, errcode.ForbiddenAccess)
			return
		}
		response.InternalError(c, "list pending orders failed")
		return
	}

	views := make([]pendingOrderView, 0, len(orders))
	tails := make(map[string]int, len(orders))
	now := time.Now()
	for i := range orders {
		o := &orders[i]
		tail := o.VerifyCode
		if len(tail) > 3 {
			tail = tail[len(tail)-3:]
		}
		tails[tail]++
		views = append(views, pendingOrderView{
			ID:             o.ID,
			MaterialType:   o.MaterialType,
			WeightKg:       o.WeightKg,
			PendingPoints:  o.PendingPoints,
			Status:         o.Status,
			VerifyCodeTail: tail,
			ExpiresAt:      o.VerifyCodeExpiresAt,
			Expired:        o.VerifyCodeExpiresAt.Before(now),
			CreatedAt:      o.CreatedAt,
			// 0 = 用户提交时没选点位，这张单还没归属任何人。
			Unassigned:     o.RecoveryPointID == 0,
			MaterialSource: materialSourceOf(o.AIConfidence),
		})
	}
	for i := range views {
		views[i].TailAmbiguous = tails[views[i].VerifyCodeTail] > 1
	}

	response.Success(c, gin.H{
		"recovery_point_id": pointID,
		"page":              page,
		"page_size":         pageSize,
		"total":             total,
		"orders":            views,
	})
}

// RegisterStock handles M-end stock registration (± weight at the point).
func (h *RecyclingHandler) RegisterStock(c *gin.Context) {
	var req struct {
		RecoveryPointID uint64  `json:"recovery_point_id" binding:"required"`
		WeightKg        float64 `json:"weight_kg" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "missing required fields")
		return
	}

	if err := h.recyclingService.IncrementStockKg(req.RecoveryPointID, req.WeightKg); err != nil {
		response.InternalError(c, "register stock failed")
		return
	}

	response.Success(c, gin.H{"message": "stock registered", "kg": req.WeightKg})
}

// ReportIssue records a recovery-point exception (FE-1), fanned out to admins.
//
//	POST /api/v1/m/report-issue  { "recovery_point_id": 1, "description": "..." }
func (h *RecyclingHandler) ReportIssue(c *gin.Context) {
	var req struct {
		RecoveryPointID uint64 `json:"recovery_point_id" binding:"required"`
		Description     string `json:"description" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "missing required fields")
		return
	}
	verifierID, _ := c.Get("m_admin_id")
	vid, _ := verifierID.(uint64)
	if err := h.recyclingService.ReportIssue(req.RecoveryPointID, vid, req.Description); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, gin.H{"message": "issue reported"})
}

// handleVerifyError maps the verify state-machine errors to the right envelope,
// surfacing the R12 errcode (4006/4007/4008) for the C-end/M-end to branch on.
func (h *RecyclingHandler) handleVerifyError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, errcode.ErrVerifyCodeInvalid):
		writeErrcode(c, errcode.VerifyCodeInvalid)
	case errors.Is(err, errcode.ErrOrderAlreadyVerified):
		writeErrcode(c, errcode.OrderAlreadyVerified)
	case errors.Is(err, errcode.ErrVerifyCodeExpired):
		writeErrcode(c, errcode.VerifyCodeExpired)
	case errors.Is(err, errcode.ErrForbiddenAccess):
		// 核销时指明了不是自己管的点位：换个账号也不会变，但换一个点位就对了。
		writeErrcode(c, errcode.ForbiddenAccess)
	default:
		response.InternalError(c, "verify failed")
	}
}

// writeErrcode writes the standard envelope with the business error code
// (§7.2) while choosing an appropriate HTTP status.
func writeErrcode(c *gin.Context, code int) {
	httpStatus := http.StatusBadRequest
	if code == errcode.OrderAlreadyVerified {
		httpStatus = http.StatusConflict
	}
	// 权限不足不是「请求格式错」：403 让客户端能区分「换个账号再试」
	// 和「这条数据本身有问题」，不必去猜错误码。
	if code == errcode.ForbiddenAccess {
		httpStatus = http.StatusForbidden
	}
	c.JSON(httpStatus, gin.H{
		"code":    code,
		"message": errcode.GetMessage(code),
		"data":    nil,
	})
}

// GetDashboard retrieves recycling statistics
func (h *RecyclingHandler) GetDashboard(c *gin.Context) {
	pendingCount, _ := h.recyclingService.CountPending()
	recentOrders, _, _ := h.recyclingService.ListByStatus("VERIFIED", 1, 5)

	response.Success(c, gin.H{
		"pending_orders": pendingCount,
		"recent_orders":  recentOrders,
		"message":        "dashboard retrieved successfully",
	})
}

// PreviewOrder estimates points and carbon reduction for a given material and
// weight without persisting an order. UX-8.
//
//	POST /api/v1/recycling-orders/preview  { "input_kg": float, "material_type": string }
func (h *RecyclingHandler) PreviewOrder(c *gin.Context) {
	var req struct {
		InputKg      float64 `json:"input_kg" binding:"required,gt=0"`
		MaterialType string  `json:"material_type" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "missing input_kg or material_type")
		return
	}

	estimatedPoints, estimatedCarbonKg, factorValue, factorUnit, factorVersion, formulaText, reviewRule, possibleRejectReasons :=
		h.recyclingService.PreviewOrder(req.MaterialType, req.InputKg)

	response.Success(c, gin.H{
		"estimated_points":        estimatedPoints,
		"estimated_carbon_kg":     estimatedCarbonKg,
		"factor_value":            factorValue,
		"factor_unit":             factorUnit,
		"factor_version":          factorVersion,
		"formula_text":            formulaText,
		"review_rule":             reviewRule,
		"possible_reject_reasons": possibleRejectReasons,
		"estimated_weight_kg":     req.InputKg,
		"material_type":           req.MaterialType,
	})
}
