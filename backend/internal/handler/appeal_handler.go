package handler

import (
	"errors"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/plastic-chain/backend/pkg/response"
)

// AppealHandler 服务 FE-10 争议申诉工单：C 端提交 / 查看，后台受理 / 裁决。
type AppealHandler struct {
	svc service.AppealService
}

// NewAppealHandler 构造申诉处理器。
func NewAppealHandler(svc service.AppealService) *AppealHandler {
	return &AppealHandler{svc: svc}
}

// Submit C 端就一笔被驳回订单提交申诉。
//
//	POST /api/v1/appeals
func (h *AppealHandler) Submit(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		response.Unauthorized(c, "unauthorized")
		return
	}
	var req service.AppealSubmitRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	row, err := h.svc.Submit(userID, req)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrAppealInvalid),
			errors.Is(err, service.ErrAppealOrderNotEligible),
			errors.Is(err, service.ErrAppealDuplicate):
			response.BadRequest(c, err.Error())
		default:
			response.InternalError(c, "failed to submit appeal")
		}
		return
	}
	response.Success(c, row)
}

// ListMine C 端拉取本人申诉工单。
//
//	GET /api/v1/appeals
func (h *AppealHandler) ListMine(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		response.Unauthorized(c, "unauthorized")
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	list, total, err := h.svc.ListMine(userID, page, pageSize)
	if err != nil {
		response.InternalError(c, "failed to list appeals")
		return
	}
	response.Paginated(c, list, total, page, pageSize)
}

// GetMine C 端查看本人单条申诉。
//
//	GET /api/v1/appeals/:id
func (h *AppealHandler) GetMine(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		response.Unauthorized(c, "unauthorized")
		return
	}
	id, err := parseIDParam(c)
	if err != nil {
		response.BadRequest(c, "invalid appeal id")
		return
	}
	a, err := h.svc.GetMine(id, userID)
	if err != nil {
		if errors.Is(err, errcode.ErrForbiddenAccess) {
			response.NotFound(c, "appeal not found")
			return
		}
		if errors.Is(err, errcode.ErrNotFound) {
			response.NotFound(c, "appeal not found")
			return
		}
		response.InternalError(c, "failed to load appeal")
		return
	}
	response.Success(c, a)
}

// List 后台工单列表，可按状态过滤。
//
//	GET /api/v1/admin/appeals?status=OPEN&page=1&page_size=20
func (h *AppealHandler) List(c *gin.Context) {
	status := c.Query("status")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	list, total, err := h.svc.List(status, page, pageSize)
	if err != nil {
		response.InternalError(c, "failed to list appeals")
		return
	}
	response.Paginated(c, list, total, page, pageSize)
}

// Overview 后台按状态分组计数。
//
//	GET /api/v1/admin/appeals/overview
func (h *AppealHandler) Overview(c *gin.Context) {
	counts, err := h.svc.Overview()
	if err != nil {
		response.InternalError(c, "failed to load overview")
		return
	}
	response.Success(c, gin.H{"by_status": counts})
}

// Resolve 后台裁决申诉：OPEN → RESOLVED / CLOSED。
//
//	POST /api/v1/admin/appeals/:id/resolve
func (h *AppealHandler) Resolve(c *gin.Context) {
	id, err := parseIDParam(c)
	if err != nil {
		response.BadRequest(c, "invalid appeal id")
		return
	}
	var req struct {
		Status     string `json:"status"`
		Resolution string `json:"resolution"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	if req.Status != "RESOLVED" && req.Status != "CLOSED" {
		response.BadRequest(c, "status 必须为 RESOLVED 或 CLOSED")
		return
	}
	handlerID := adminIDOf(c)
	if err := h.svc.Resolve(id, handlerID, req.Status, req.Resolution); err != nil {
		switch {
		case errors.Is(err, service.ErrAppealTransition), errors.Is(err, service.ErrAppealInvalid):
			response.BadRequest(c, err.Error())
		case errors.Is(err, errcode.ErrNotFound):
			response.NotFound(c, "appeal not found")
		default:
			response.InternalError(c, "failed to resolve appeal")
		}
		return
	}
	response.Success(c, gin.H{"id": id, "status": req.Status})
}
