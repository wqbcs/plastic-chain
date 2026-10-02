package handler

import (
	"fmt"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/response"
)

// OrgCertOpenHandler exposes the read-only producer-certification verify
// endpoint under /api/v1/open (CO-3). It is guarded by middleware.APIKeyAuth
// plus the shared carbonLimiter and NEVER writes — no login required (§7.7).
type OrgCertOpenHandler struct {
	orgCertSvc service.OrganizationCertService
}

// NewOrgCertOpenHandler builds an OrgCertOpenHandler.
func NewOrgCertOpenHandler(orgCertSvc service.OrganizationCertService) *OrgCertOpenHandler {
	return &OrgCertOpenHandler{orgCertSvc: orgCertSvc}
}

// Verify returns the read-only certification aggregate for an organization,
// including the tamper-evidence payload hash for third-party recomputation.
func (h *OrgCertOpenHandler) Verify(c *gin.Context) {
	orgID, err := strconv.ParseUint(c.Param("org_id"), 10, 64)
	if err != nil || orgID == 0 {
		response.BadRequest(c, "missing organization id")
		return
	}
	resp, err := h.orgCertSvc.VerifyOrgCert(orgID)
	if err != nil {
		mapServiceError(c, err)
		return
	}
	response.Success(c, resp)
}

// VerifyChain walks the producer certificate tamper-evidence chain.
func (h *OrgCertOpenHandler) VerifyChain(c *gin.Context) {
	result, err := h.orgCertSvc.VerifyOrgChain()
	if err != nil {
		response.InternalError(c, fmt.Sprintf("org cert chain verify failed: %v", err))
		return
	}
	response.Success(c, result)
}

// Checkpoint returns the producer-chain head for external anchoring.
func (h *OrgCertOpenHandler) Checkpoint(c *gin.Context) {
	result, err := h.orgCertSvc.ProducerCheckpoint()
	if err != nil {
		response.InternalError(c, fmt.Sprintf("org cert checkpoint failed: %v", err))
		return
	}
	response.Success(c, result)
}
