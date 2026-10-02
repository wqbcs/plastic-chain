package handler

import (
	"errors"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/plastic-chain/backend/pkg/response"
)

// ProcessingShopHandler exposes the FE-2 processing-shop collaboration endpoints
// (admin console). All writes enforce "this shop" data isolation via the service
// layer (shop.operator.<adminID> SysConfig binding).
type ProcessingShopHandler struct {
	svc service.ProcessingShopService
}

// NewProcessingShopHandler builds a ProcessingShopHandler.
func NewProcessingShopHandler(svc service.ProcessingShopService) *ProcessingShopHandler {
	return &ProcessingShopHandler{svc: svc}
}

// ListShops returns PROCESSING_SHOP organizations (allocate dropdown).
func (h *ProcessingShopHandler) ListShops(c *gin.Context) {
	adminID := adminIDOf(c)
	shops, err := h.svc.ListShops(adminID)
	if err != nil {
		mapServiceError(c, err)
		return
	}
	response.Success(c, gin.H{"shops": shops})
}

// CreateBatch allocates / creates a new production batch for the operator's shop.
func (h *ProcessingShopHandler) CreateBatch(c *gin.Context) {
	adminID := adminIDOf(c)
	var req service.AllocateBatchReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid body")
		return
	}
	batch, err := h.svc.AllocateBatch(adminID, req)
	if err != nil {
		mapServiceError(c, err)
		return
	}
	response.Created(c, batch)
}

// ListBatches returns the operator's shop batches (org-isolated, paged).
func (h *ProcessingShopHandler) ListBatches(c *gin.Context) {
	adminID := adminIDOf(c)
	q := dto.ParseListQuery(c)
	items, total, err := h.svc.ListBatches(adminID, q)
	if err != nil {
		mapServiceError(c, err)
		return
	}
	response.Paginated(c, items, total, q.Page, q.PageSize)
}

// BatchDetail returns a single batch (org-isolated).
func (h *ProcessingShopHandler) BatchDetail(c *gin.Context) {
	adminID := adminIDOf(c)
	id, err := parseIDParam(c)
	if err != nil {
		response.BadRequest(c, "missing batch id")
		return
	}
	batch, err := h.svc.GetBatch(adminID, id)
	if err != nil {
		mapServiceError(c, err)
		return
	}
	response.Success(c, batch)
}

// Advance drives the batch forward through the state machine.
func (h *ProcessingShopHandler) Advance(c *gin.Context) {
	adminID := adminIDOf(c)
	id, err := parseIDParam(c)
	if err != nil {
		response.BadRequest(c, "missing batch id")
		return
	}
	var req struct {
		ToStatus string `json:"to_status"`
		Remark   string `json:"remark"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid body")
		return
	}
	if req.ToStatus == "" {
		response.BadRequest(c, "to_status is required")
		return
	}
	if err := h.svc.AdvanceStatus(adminID, id, req.ToStatus, req.Remark); err != nil {
		mapServiceError(c, err)
		return
	}
	response.Success(c, gin.H{"updated": true})
}

// RecordProduct records finished-product dual metering + generates a trace code.
func (h *ProcessingShopHandler) RecordProduct(c *gin.Context) {
	adminID := adminIDOf(c)
	id, err := parseIDParam(c)
	if err != nil {
		response.BadRequest(c, "missing batch id")
		return
	}
	var req service.RecordOutputReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid body")
		return
	}
	if req.InputKg < 0 || req.OutputKg < 0 {
		response.BadRequest(c, "weights must be non-negative")
		return
	}
	traceCode, err := h.svc.RecordOutput(adminID, id, req)
	if err != nil {
		mapServiceError(c, err)
		return
	}
	response.Success(c, gin.H{"trace_code": traceCode, "status": "DONE"})
}

// ===== helpers =====

func adminIDOf(c *gin.Context) uint64 {
	if v, ok := c.Get("admin_id"); ok {
		if id, ok := v.(uint64); ok {
			return id
		}
	}
	return 0
}

func parseIDParam(c *gin.Context) (uint64, error) {
	return strconv.ParseUint(c.Param("id"), 10, 64)
}

// mapServiceError translates a service-layer error into the unified envelope.
// It always returns an HTTP status plus the integer business code from errcode.
func mapServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, errcode.ErrBatchNotFound),
		errors.Is(err, errcode.ErrCertNotFound),
		errors.Is(err, errcode.ErrNotFound):
		c.JSON(404, gin.H{"code": errcodeFromErr(err, errcode.NotFound), "message": err.Error(), "data": nil})
	case errors.Is(err, errcode.ErrBatchInvalidTransition):
		c.JSON(400, gin.H{"code": errcode.BatchInvalidTransition, "message": err.Error(), "data": nil})
	case errors.Is(err, errcode.ErrShopNotBound):
		c.JSON(403, gin.H{"code": errcode.ShopNotBound, "message": err.Error(), "data": nil})
	case errors.Is(err, errcode.ErrForbiddenAccess):
		c.JSON(403, gin.H{"code": errcode.ForbiddenAccess, "message": err.Error(), "data": nil})
	case errors.Is(err, errcode.ErrInvalidParam):
		c.JSON(400, gin.H{"code": errcode.BadRequestParam, "message": err.Error(), "data": nil})
	default:
		c.JSON(500, gin.H{"code": errcode.DatabaseError, "message": "internal error", "data": nil})
	}
}

// errcodeFromErr resolves the integer code for a not-found sentinel.
func errcodeFromErr(err error, fallback int) int {
	switch {
	case errors.Is(err, errcode.ErrBatchNotFound):
		return errcode.BatchNotFound
	case errors.Is(err, errcode.ErrCertNotFound):
		return errcode.CertNotFound
	default:
		return fallback
	}
}
