package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/response"
)

// SatisfactionHandler serves the R13 P1 UX-4 NPS·CSI satisfaction surveys:
// C-end submit + throttle check, admin aggregate metrics.
type SatisfactionHandler struct {
	svc service.SatisfactionService
}

// NewSatisfactionHandler builds a SatisfactionHandler.
func NewSatisfactionHandler(svc service.SatisfactionService) *SatisfactionHandler {
	return &SatisfactionHandler{svc: svc}
}

// Submit records an NPS/CSAT response for the authenticated user.
//
//	POST /api/v1/satisfaction/submit
func (h *SatisfactionHandler) Submit(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		response.Unauthorized(c, "unauthorized")
		return
	}
	var req service.SatisfactionSubmitRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	row, err := h.svc.Submit(userID, req)
	if err != nil {
		switch err {
		case service.ErrSatisfactionThrottled:
			// 30-day throttle: treated as a soft "already participated" (200).
			response.Success(c, gin.H{"ok": false, "throttled": true, "message": "您最近已参与调研，感谢支持"})
			return
		case service.ErrSatisfactionInvalid:
			response.BadRequest(c, "nps_score 须为 0-10，csat_score 须为 1-5，且至少填一项")
			return
		default:
			response.InternalError(c, "failed to submit survey")
			return
		}
	}
	response.Success(c, row)
}

// CanSubmit reports whether the current user may submit a survey now.
//
//	GET /api/v1/satisfaction/can-submit
func (h *SatisfactionHandler) CanSubmit(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		response.Unauthorized(c, "unauthorized")
		return
	}
	can, err := h.svc.CanSubmit(userID)
	if err != nil {
		response.InternalError(c, "failed to check")
		return
	}
	response.Success(c, gin.H{"can_submit": can})
}

// Aggregate returns NPS/CSAT/CSI metrics for a scope (admin).
//
//	GET /api/v1/admin/satisfaction/aggregate?scope=global
func (h *SatisfactionHandler) Aggregate(c *gin.Context) {
	scope := c.DefaultQuery("scope", "global")
	agg, err := h.svc.Aggregate(scope)
	if err != nil {
		response.InternalError(c, "failed to aggregate")
		return
	}
	response.Success(c, agg)
}
