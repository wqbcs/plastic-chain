package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/response"
)

// CertHandler exposes the FE-5 certificate endpoints:
//   - C-end (AuthRequired): list / issue / view my certificates
//   - Public (APIKeyAuth): read-only carbon-wellbeing aggregate
type CertHandler struct {
	svc service.CertService
}

// NewCertHandler builds a CertHandler.
func NewCertHandler(svc service.CertService) *CertHandler {
	return &CertHandler{svc: svc}
}

// MyCertificates returns the current user's issued certificates.
func (h *CertHandler) MyCertificates(c *gin.Context) {
	userID := userIDOf(c)
	certs, err := h.svc.ListMine(userID)
	if err != nil {
		mapServiceError(c, err)
		return
	}
	response.Success(c, gin.H{"certificates": certs})
}

// Issue issues a new carbon-reduction certificate (USER self / TEAM as captain).
func (h *CertHandler) Issue(c *gin.Context) {
	userID := userIDOf(c)
	var req service.IssueCertReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid body")
		return
	}
	cert, err := h.svc.IssueCert(userID, req)
	if err != nil {
		mapServiceError(c, err)
		return
	}
	response.Created(c, cert)
}

// View looks up / verifies a certificate by its cert_no.
func (h *CertHandler) View(c *gin.Context) {
	no := c.Param("cert_no")
	if no == "" {
		response.BadRequest(c, "missing cert_no")
		return
	}
	cert, err := h.svc.GetByCertNo(no)
	if err != nil {
		mapServiceError(c, err)
		return
	}
	response.Success(c, cert)
}

// PublicCarbon returns the read-only carbon-wellbeing aggregate for a user or team.
// Guarded by middleware.APIKeyAuth; user_id / team_id come from query params.
func (h *CertHandler) PublicCarbon(c *gin.Context) {
	userID, _ := strconv.ParseUint(c.DefaultQuery("user_id", "0"), 10, 64)
	teamID, _ := strconv.ParseUint(c.DefaultQuery("team_id", "0"), 10, 64)
	view, err := h.svc.GetPublicView(userID, teamID)
	if err != nil {
		mapServiceError(c, err)
		return
	}
	response.Success(c, view)
}

// userIDOf extracts the authenticated user id set by AuthRequired.
func userIDOf(c *gin.Context) uint64 {
	if v, ok := c.Get("user_id"); ok {
		if id, ok := v.(uint64); ok {
			return id
		}
	}
	return 0
}
