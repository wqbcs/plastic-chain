package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/response"
)

// DispatchHandler exposes the R12 FE-4 dispatch admin endpoints: the read-only
// board, the task list, manual reassignment, the carbon summary and the
// all-platform TEAM certificate issuance. All heavy lifting (distance / capacity
// / carbon / reassign sync) lives in DispatchService, so the handler stays thin.
type DispatchHandler struct {
	dispatchSvc service.DispatchService
	certSvc     service.CertService
}

// NewDispatchHandler builds a DispatchHandler.
func NewDispatchHandler(dispatchSvc service.DispatchService, certSvc service.CertService) *DispatchHandler {
	return &DispatchHandler{dispatchSvc: dispatchSvc, certSvc: certSvc}
}

// Board returns the read-only per-point load aggregate.
//
//	GET /api/v1/admin/dispatch/board?date=YYYY-MM-DD
func (h *DispatchHandler) Board(c *gin.Context) {
	date := c.DefaultQuery("date", "")
	loads, err := h.dispatchSvc.Board(date)
	if err != nil {
		response.InternalError(c, "failed to load dispatch board")
		return
	}
	response.Success(c, gin.H{"boards": loads})
}

// ListTasks returns paginated dispatch tasks (optionally filtered by status).
//
//	GET /api/v1/admin/dispatch/tasks?page=1&page_size=20&status=ASSIGNED
func (h *DispatchHandler) ListTasks(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	status := c.Query("status")
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	tasks, total, err := h.dispatchSvc.ListTasks(page, pageSize, status)
	if err != nil {
		response.InternalError(c, "failed to list dispatch tasks")
		return
	}
	response.Paginated(c, tasks, total, page, pageSize)
}

// Reassign performs a manual override of a dispatch task.
//
//	POST /api/v1/admin/dispatch/tasks/:id/reassign  { "new_point_id": 1, "note": "..." }
func (h *DispatchHandler) Reassign(c *gin.Context) {
	id, err := parseIDParam(c)
	if err != nil {
		response.BadRequest(c, "missing task id")
		return
	}
	var req struct {
		NewPointID uint64 `json:"new_point_id" binding:"required"`
		Note       string `json:"note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "missing new_point_id")
		return
	}
	operatorID := adminIDOf(c)
	task, err := h.dispatchSvc.Reassign(id, req.NewPointID, operatorID, req.Note)
	if err != nil {
		mapServiceError(c, err)
		return
	}
	response.Success(c, gin.H{"task": task, "new_point_id": req.NewPointID})
}

// CarbonSummary returns the all-platform implicit carbon reduction sum.
//
//	GET /api/v1/admin/dispatch/carbon-summary?from=YYYY-MM-DD&to=YYYY-MM-DD
func (h *DispatchHandler) CarbonSummary(c *gin.Context) {
	from := c.Query("from")
	to := c.Query("to")
	sum, err := h.dispatchSvc.SumSavedCarbon(from, to)
	if err != nil {
		response.InternalError(c, "failed to compute carbon summary")
		return
	}
	response.Success(c, gin.H{
		"saved_carbon_kg": sum,
		"from":            from,
		"to":              to,
		"subject_type":    model.CertSubjectTeam,
		"subject_id":      0,
	})
}

// IssueTeamCert issues an all-platform TEAM carbon-reduction certificate (R9).
// The carbon amount defaults to the current all-platform implicit reduction
// sum, or can be supplied explicitly via `carbon_kg`.
//
//	POST /api/v1/admin/dispatch/certificates/team  { "carbon_kg": 0 }
func (h *DispatchHandler) IssueTeamCert(c *gin.Context) {
	var req struct {
		CarbonKg *float64 `json:"carbon_kg"`
	}
	_ = c.ShouldBindJSON(&req)

	var carbonKg float64
	if req.CarbonKg != nil {
		carbonKg = *req.CarbonKg
	} else {
		sum, err := h.dispatchSvc.SumSavedCarbon("", "")
		if err != nil {
			response.InternalError(c, "failed to compute carbon summary")
			return
		}
		carbonKg = sum
	}

	operatorID := adminIDOf(c)
	cert, err := h.certSvc.IssueTeamCarbon(carbonKg, operatorID)
	if err != nil {
		mapServiceError(c, err)
		return
	}
	response.Created(c, cert)
}
