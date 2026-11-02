package handler

// SubscriptionHandler SaaS 订阅/套餐/计费/合作伙伴端点。
// 本文件由 stub_handlers.go 按域拆分而来（纯机械移动，零行为变化）。
import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/response"
)

// SubscriptionHandler manages SaaS subscriptions.
type SubscriptionHandler struct {
	planService        service.PlanService
	subscriptionSvc    service.SubscriptionService
	billingService     service.BillingService
	partnershipService service.PartnershipService
}

// NewSubscriptionHandler creates a new SubscriptionHandler.
func NewSubscriptionHandler(
	planService service.PlanService,
	subscriptionSvc service.SubscriptionService,
	billingService service.BillingService,
	partnershipService service.PartnershipService,
) *SubscriptionHandler {
	return &SubscriptionHandler{
		planService:        planService,
		subscriptionSvc:    subscriptionSvc,
		billingService:     billingService,
		partnershipService: partnershipService,
	}
}

func (h *SubscriptionHandler) ListPlans(c *gin.Context) {
	plans, err := h.planService.ListPlans()
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": plans})
}

func (h *SubscriptionHandler) CreatePlan(c *gin.Context) {
	var req service.CreatePlanReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "missing required fields")
		return
	}
	plan, err := h.planService.CreatePlan(req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": plan})
}

func (h *SubscriptionHandler) GetPlan(c *gin.Context) {
	if h.planService == nil {
		response.Error(c, http.StatusInternalServerError, "subscription service not configured")
		return
	}
	idStr := c.Param("id")
	var id uint64
	if _, err := fmt.Sscanf(idStr, "%d", &id); err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	plan, err := h.planService.GetPlan(id)
	if err != nil {
		if err.Error() == "plan not found" {
			response.NotFound(c, "plan not found")
			return
		}
		response.InternalError(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": plan})
}

func (h *SubscriptionHandler) UpdatePlan(c *gin.Context) {
	if h.planService == nil {
		response.Error(c, http.StatusInternalServerError, "subscription service not configured")
		return
	}
	idStr := c.Param("id")
	var id uint64
	if _, err := fmt.Sscanf(idStr, "%d", &id); err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	var req service.UpdatePlanReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	plan, err := h.planService.UpdatePlan(id, req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": plan})
}

func (h *SubscriptionHandler) ArchivePlan(c *gin.Context) {
	if h.planService == nil {
		response.Error(c, http.StatusInternalServerError, "subscription service not configured")
		return
	}
	idStr := c.Param("id")
	var id uint64
	if _, err := fmt.Sscanf(idStr, "%d", &id); err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	if err := h.planService.ArchivePlan(id); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
func (h *SubscriptionHandler) GetSubscription(c *gin.Context) {
	if h.subscriptionSvc == nil {
		response.Error(c, http.StatusInternalServerError, "subscription service not configured")
		return
	}
	userID, _ := c.Get("user_id")
	if _, ok := userID.(uint64); !ok {
		// Check admin_id fallback
		adminID, hasAdmin := c.Get("admin_id")
		if !hasAdmin {
			response.Error(c, http.StatusForbidden, "forbidden")
			return
		}
		customerID, _ := adminID.(uint64)
		sub, err := h.subscriptionSvc.GetSubscription(customerID)
		if err != nil {
			response.NotFound(c, "subscription not found")
			return
		}
		c.JSON(http.StatusOK, gin.H{"data": sub})
		return
	}
	customerID, _ := userID.(uint64)
	sub, err := h.subscriptionSvc.GetSubscription(customerID)
	if err != nil {
		if err.Error() == "subscription not found" {
			response.NotFound(c, "subscription not found")
			return
		}
		response.InternalError(c, err.Error())
		return
	}
	// Enrich with plan info
	plan, err := h.planService.GetPlan(sub.PlanID)
	if err == nil && plan != nil {
		// Return enriched data
		c.JSON(http.StatusOK, gin.H{"data": gin.H{
			"plan_code": plan.Code,
			"plan_name": plan.Name,
		}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": sub})
}

func (h *SubscriptionHandler) Subscribe(c *gin.Context) {
	userID, _ := c.Get("user_id")
	if _, ok := userID.(uint64); !ok {
		response.Error(c, http.StatusForbidden, "forbidden")
		return
	}
	customerID, _ := userID.(uint64)
	var req struct {
		PlanCode string `json:"plan_code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "missing required fields")
		return
	}
	sub, err := h.subscriptionSvc.Subscribe(customerID, req.PlanCode)
	if err != nil {
		if err.Error() == "plan not found" || err.Error() == "plan is not active" {
			response.BadRequest(c, err.Error())
			return
		}
		if err.Error() == "customer already has active subscription" {
			response.BadRequest(c, err.Error())
			return
		}
		response.InternalError(c, err.Error())
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": sub})
}

func (h *SubscriptionHandler) CancelSubscription(c *gin.Context) {
	userID, _ := c.Get("user_id")
	if _, ok := userID.(uint64); !ok {
		response.Error(c, http.StatusForbidden, "forbidden")
		return
	}
	customerID, _ := userID.(uint64)
	if err := h.subscriptionSvc.CancelSubscription(customerID); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (h *SubscriptionHandler) UpgradeSubscription(c *gin.Context) {
	userID, _ := c.Get("user_id")
	if _, ok := userID.(uint64); !ok {
		response.Error(c, http.StatusForbidden, "forbidden")
		return
	}
	customerID, _ := userID.(uint64)
	var req struct {
		PlanCode string `json:"plan_code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "missing required fields")
		return
	}
	sub, err := h.subscriptionSvc.Upgrade(customerID, req.PlanCode)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": sub})
}

func (h *SubscriptionHandler) CheckQuota(c *gin.Context) {
	userID, _ := c.Get("user_id")
	if _, ok := userID.(uint64); !ok {
		response.Error(c, http.StatusForbidden, "forbidden")
		return
	}
	customerID, _ := userID.(uint64)
	metricParam := c.Query("metric")
	var metric model.MeteringMetric
	if metricParam != "" {
		metric = model.MeteringMetricFromString(metricParam)
	}
	if metric == model.MetricInvalid {
		metric = model.MetricPassport
	}
	allowed, err := h.subscriptionSvc.CheckQuota(customerID, metric)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"quota": 100, "allowed": allowed}})
}

func (h *SubscriptionHandler) GenerateBillingSnapshot(c *gin.Context) {
	userID, _ := c.Get("user_id")
	if _, ok := userID.(uint64); !ok {
		response.Error(c, http.StatusForbidden, "forbidden")
		return
	}
	customerID, _ := userID.(uint64)
	snapshot, err := h.billingService.GenerateSnapshot(customerID)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": snapshot})
}

func (h *SubscriptionHandler) GetBillingSnapshots(c *gin.Context) {
	userID, _ := c.Get("user_id")
	if _, ok := userID.(uint64); !ok {
		response.Error(c, http.StatusForbidden, "forbidden")
		return
	}
	customerID, _ := userID.(uint64)
	snapshots, err := h.billingService.GetSnapshots(customerID)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": snapshots})
}

func (h *SubscriptionHandler) ListPartnerships(c *gin.Context) {
	partnerships, err := h.partnershipService.ListPartnerships()
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": partnerships})
}

func (h *SubscriptionHandler) CreatePartnership(c *gin.Context) {
	var req service.CreatePartnershipReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "missing required fields")
		return
	}
	partnership, err := h.partnershipService.CreatePartnership(req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": partnership})
}

func (h *SubscriptionHandler) GetPartnership(c *gin.Context) {
	idStr := c.Param("id")
	var id uint64
	if _, err := fmt.Sscanf(idStr, "%d", &id); err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	partnership, err := h.partnershipService.GetPartnership(id)
	if err != nil {
		if err.Error() == "partnership not found" {
			response.NotFound(c, "partnership not found")
			return
		}
		response.InternalError(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": partnership})
}

func (h *SubscriptionHandler) UpdatePartnership(c *gin.Context) {
	idStr := c.Param("id")
	var id uint64
	if _, err := fmt.Sscanf(idStr, "%d", &id); err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	var req service.UpdatePartnershipReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	partnership, err := h.partnershipService.UpdatePartnership(id, req)
	if err != nil {
		if err.Error() == "partnership not found" {
			response.BadRequest(c, "partnership not found")
			return
		}
		response.InternalError(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": partnership})
}

func (h *SubscriptionHandler) RecordReferral(c *gin.Context) {
	userID, _ := c.Get("user_id")
	if _, ok := userID.(uint64); !ok {
		response.Error(c, http.StatusForbidden, "forbidden")
		return
	}
	customerID, _ := userID.(uint64)
	idStr := c.Param("id")
	var partnershipID uint64
	if _, err := fmt.Sscanf(idStr, "%d", &partnershipID); err != nil {
		response.BadRequest(c, "invalid partnership id")
		return
	}
	var req struct {
		CustomerID uint64 `json:"customer_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.CustomerID == 0 {
		response.BadRequest(c, "customer_id is required")
		return
	}
	customerID = req.CustomerID
	if err := h.partnershipService.RecordReferral(partnershipID, customerID); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
func (h *SubscriptionHandler) MeterEvent(c *gin.Context) {
	var req struct {
		CustomerID uint64  `json:"customer_id" binding:"required"`
		Metric     string  `json:"metric" binding:"required"`
		Quantity   float64 `json:"quantity" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "missing required fields")
		return
	}

	metric := model.MeteringMetricFromString(req.Metric)
	if metric == model.MetricInvalid {
		response.BadRequest(c, "invalid metric")
		return
	}

	userID, _ := c.Get("user_id")
	customerID, ok := userID.(uint64)
	if !ok {
		customerID = req.CustomerID
	}

	idempotencyKey := model.GenerateIdempotencyKey(customerID, metric, req.Quantity)

	switch metric {
	case model.MetricPassport:
		if err := h.subscriptionSvc.MeterPassport(customerID, idempotencyKey); err != nil {
			response.BadRequest(c, err.Error())
			return
		}
	case model.MetricAPICall:
		if err := h.subscriptionSvc.MeterAPICall(customerID, idempotencyKey); err != nil {
			response.BadRequest(c, err.Error())
			return
		}
	default:
		// Unknown metrics are accepted (no-op)
	}

	c.JSON(http.StatusOK, gin.H{"status": "metered"})
}
