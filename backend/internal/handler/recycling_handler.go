package handler

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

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
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}

	order, err := h.recyclingService.SubmitOrder(userID.(uint64), model.RecyclingOrderCreateRequest{
		MaterialType: req.MaterialType,
		WeightKg:     req.EstWeightKg,
		OriginLat:    req.OriginLat,
		OriginLng:    req.OriginLng,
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
//	POST /api/v1/m/verify-delivery  { "verification_code": "..." }
func (h *RecyclingHandler) VerifyDelivery(c *gin.Context) {
	var req struct {
		VerificationCode string `json:"verification_code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "missing verification code")
		return
	}
	verifierID, _ := c.Get("m_admin_id")
	vid, _ := verifierID.(uint64)

	result, err := h.recyclingService.VerifyOrder(req.VerificationCode, vid)
	if err != nil {
		h.handleVerifyError(c, err)
		return
	}
	// F2 / P1-4 second beat: the verified, calibrated ack. points_awarded is
	// the actual credit; the delta from the optimistic estimate is disclosed
	// (anti-greenwashing) so "promised N, delivered M" is explicit.
	verifyBody := gin.H{
		"status":   result.Order.Status,
		"points":   result.PointsAwarded,
		"order_id": result.Order.ID,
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
//	POST /api/v1/m/reject  { "verification_code": "...", "reason": "..." }
func (h *RecyclingHandler) RejectOrder(c *gin.Context) {
	var req struct {
		VerificationCode string `json:"verification_code" binding:"required"`
		Reason           string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "missing verification_code")
		return
	}
	if err := h.recyclingService.RejectOrder(req.VerificationCode, req.Reason); err != nil {
		if errors.Is(err, errcode.ErrVerifyCodeInvalid) {
			writeErrcode(c, errcode.VerifyCodeInvalid)
			return
		}
		response.InternalError(c, "reject failed")
		return
	}
	response.Success(c, gin.H{"status": "REJECTED"})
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
