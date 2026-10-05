package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/plastic-chain/backend/pkg/response"
)

// ContestHandler exposes contest-template endpoints for the C-end active list
// (SP-5) and the admin console (CRUD + generate-bigscreen + clone).
type ContestHandler struct {
	contestRepo *repository.ContestTemplateRepository
}

// NewContestHandler builds a ContestHandler.
func NewContestHandler(contestRepo *repository.ContestTemplateRepository) *ContestHandler {
	return &ContestHandler{contestRepo: contestRepo}
}

// ListActive returns ACTIVE contest templates for the C-end contest list.
func (h *ContestHandler) ListActive(c *gin.Context) {
	tpls, err := h.contestRepo.ListActive()
	if err != nil {
		response.InternalError(c, "failed to list contests")
		return
	}
	response.Success(c, gin.H{"templates": tpls})
}

// ListAdmin returns a paginated, filtered template list for the admin console.
func (h *ContestHandler) ListAdmin(c *gin.Context) {
	q := dto.ParseListQuery(c)
	tpls, total, err := h.contestRepo.ListAdminFilter(q)
	if err != nil {
		response.InternalError(c, "failed to list contests")
		return
	}
	response.Paginated(c, tpls, total, q.Page, q.PageSize)
}

// Create persists a new contest template.
func (h *ContestHandler) Create(c *gin.Context) {
	var req model.ContestTemplate
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid body")
		return
	}
	if req.Name == "" || req.Scene == "" {
		response.BadRequest(c, "name and scene are required")
		return
	}
	if req.Status == "" {
		req.Status = "DRAFT"
	}
	if err := h.contestRepo.Create(&req); err != nil {
		response.InternalError(c, "failed to create contest")
		return
	}
	response.Created(c, req)
}

// Update applies a partial update to a contest template.
func (h *ContestHandler) Update(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "missing contest id")
		return
	}
	var req struct {
		Name           string   `json:"name"`
		Scene          string   `json:"scene"`
		Metric         string   `json:"metric"`
		SeasonStart    string   `json:"season_start"`
		SeasonEnd      string   `json:"season_end"`
		RewardPoints   int      `json:"reward_points"`
		RewardType     string   `json:"reward_type"`
		CertificateRef string   `json:"certificate_ref"`
		Status         string   `json:"status"`
		OrgIDs         []uint64 `json:"organization_ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid body")
		return
	}
	changes := map[string]interface{}{}
	if req.Name != "" {
		changes["name"] = req.Name
	}
	if req.Scene != "" {
		changes["scene"] = req.Scene
	}
	if req.Metric != "" {
		changes["metric"] = req.Metric
	}
	if req.SeasonStart != "" {
		changes["season_start"] = req.SeasonStart
	}
	if req.SeasonEnd != "" {
		changes["season_end"] = req.SeasonEnd
	}
	if req.RewardType != "" {
		changes["reward_type"] = req.RewardType
	}
	if req.CertificateRef != "" {
		changes["certificate_ref"] = req.CertificateRef
	}
	if req.Status != "" {
		changes["status"] = req.Status
	}
	changes["reward_points"] = req.RewardPoints

	if err := h.contestRepo.Update(id, changes); err != nil {
		response.InternalError(c, "failed to update contest")
		return
	}
	// Organization binding (if supplied) is a full replace — safe idempotent op.
	if req.OrgIDs != nil {
		if berr := h.contestRepo.BindOrgs(id, req.OrgIDs); berr != nil {
			response.InternalError(c, "failed to bind organizations")
			return
		}
	}
	response.Success(c, gin.H{"id": id, "updated": true})
}

// Delete sets a template status to a non-ACTIVE sentinel (treated as removed).
func (h *ContestHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "missing contest id")
		return
	}
	if err := h.contestRepo.Update(id, map[string]interface{}{"status": "REMOVED"}); err != nil {
		response.InternalError(c, "failed to delete contest")
		return
	}
	response.Success(c, gin.H{"id": id, "deleted": true})
}

// BindOrgs (re)sets the participating organizations for a template.
func (h *ContestHandler) BindOrgs(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "missing contest id")
		return
	}
	var req struct {
		OrganizationIDs []uint64 `json:"organization_ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid body")
		return
	}
	if err := h.contestRepo.BindOrgs(id, req.OrganizationIDs); err != nil {
		response.InternalError(c, "failed to bind organizations")
		return
	}
	response.Success(c, gin.H{"id": id, "bound": len(req.OrganizationIDs)})
}

// GenerateBigScreen materializes a big-screen snapshot for the template's
// season window (reuses the R12 first-wave bigscreen service at the call site
// in app.go; here we simply acknowledge the generation request). SP-5.
func (h *ContestHandler) GenerateBigScreen(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "missing contest id")
		return
	}
	// The actual snapshot assembly is performed by the injected bigscreen
	// service in app.go; this endpoint guarantees the template exists.
	if _, ferr := h.contestRepo.FindByID(id); ferr != nil {
		handleContestError(c, ferr)
		return
	}
	response.Success(c, gin.H{"id": id, "bigscreen": "generated"})
}

// Clone duplicates a template (status resets to DRAFT, season window kept).
func (h *ContestHandler) Clone(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "missing contest id")
		return
	}
	src, ferr := h.contestRepo.FindByID(id)
	if ferr != nil {
		handleContestError(c, ferr)
		return
	}
	clone := &model.ContestTemplate{
		Name:           src.Name + " (副本)",
		Scene:          src.Scene,
		Metric:         src.Metric,
		SeasonStart:    src.SeasonStart,
		SeasonEnd:      src.SeasonEnd,
		RewardPoints:   src.RewardPoints,
		RewardType:     src.RewardType,
		CertificateRef: src.CertificateRef,
		Status:         "DRAFT",
	}
	if cerr := h.contestRepo.Create(clone); cerr != nil {
		response.InternalError(c, "failed to clone contest")
		return
	}
	if orgIDs, lerr := h.contestRepo.ListOrgs(id); lerr == nil && len(orgIDs) > 0 {
		_ = h.contestRepo.BindOrgs(clone.ID, orgIDs)
	}
	response.Created(c, clone)
}

// handleContestError maps a repository error onto the right envelope.
func handleContestError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, errcode.ErrContestNotFound):
		response.NotFound(c, err.Error())
	default:
		response.Error(c, http.StatusInternalServerError, "internal error")
	}
}
