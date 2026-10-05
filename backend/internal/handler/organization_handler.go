package handler

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/response"
)

// OrganizationHandler exposes organization endpoints for the C-end league page
// (active list) and the admin console (CRUD). SP-3. The Update endpoint also
// accepts the CO-3 producer-certification fields and delegates them to
// OrganizationCertService.
type OrganizationHandler struct {
	orgRepo    *repository.OrganizationRepository
	orgCertSvc service.OrganizationCertService
}

// NewOrganizationHandler builds an OrganizationHandler.
func NewOrganizationHandler(orgRepo *repository.OrganizationRepository, orgCertSvc service.OrganizationCertService) *OrganizationHandler {
	return &OrganizationHandler{orgRepo: orgRepo, orgCertSvc: orgCertSvc}
}

// ListActive returns ACTIVE organizations for the C-end league page.
func (h *OrganizationHandler) ListActive(c *gin.Context) {
	orgs, err := h.orgRepo.ListActive()
	if err != nil {
		response.InternalError(c, "failed to list organizations")
		return
	}
	response.Success(c, gin.H{"organizations": orgs})
}

// ListAdmin returns a paginated, filtered organization list for the admin console.
func (h *OrganizationHandler) ListAdmin(c *gin.Context) {
	q := dto.ParseListQuery(c)
	orgs, total, err := h.orgRepo.ListAdminFilter(q)
	if err != nil {
		response.InternalError(c, "failed to list organizations")
		return
	}
	response.Paginated(c, orgs, total, q.Page, q.PageSize)
}

// Create persists a new organization from the admin console body.
func (h *OrganizationHandler) Create(c *gin.Context) {
	var req struct {
		Name   string `json:"name"`
		Type   string `json:"type"`
		Status string `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid body")
		return
	}
	if req.Name == "" {
		response.BadRequest(c, "name is required")
		return
	}
	org := &model.Organization{Name: req.Name}
	if req.Type != "" {
		org.Type = req.Type
	}
	if req.Status != "" {
		org.Status = req.Status
	}
	if err := h.orgRepo.Create(org); err != nil {
		response.InternalError(c, "failed to create organization")
		return
	}
	response.Created(c, org)
}

// Update applies a partial update to an organization. It handles the basic
// fields (name/type/status) directly, and delegates any CO-3 producer-
// certification fields to OrganizationCertService.UpdateCert (operator taken
// from the AdminAuth `admin_id` context value).
func (h *OrganizationHandler) Update(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "missing organization id")
		return
	}
	var req struct {
		Name   string `json:"name"`
		Type   string `json:"type"`
		Status string `json:"status"`
		// CO-3 producer-certification fields (delegated to OrganizationCertService).
		Certified      *bool      `json:"certified"`
		CertType       string     `json:"cert_type"`
		CertNo         string     `json:"cert_no"`
		CertIssuedAt   *time.Time `json:"cert_issued_at"`
		CertExpiresAt  *time.Time `json:"cert_expires_at"`
		CertLogoURL    string     `json:"cert_logo_url"`
		FactoryTourURL string     `json:"factory_tour_url"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid body")
		return
	}

	// Basic org fields are applied directly.
	basicChanges := map[string]interface{}{}
	if req.Name != "" {
		basicChanges["name"] = req.Name
	}
	if req.Type != "" {
		basicChanges["type"] = req.Type
	}
	if req.Status != "" {
		basicChanges["status"] = req.Status
	}
	if len(basicChanges) > 0 {
		if err := h.orgRepo.Update(id, basicChanges); err != nil {
			response.InternalError(c, "failed to update organization")
			return
		}
	}

	// Certification fields (if any) are delegated to the cert service.
	hasCertField := req.Certified != nil || req.CertType != "" || req.CertNo != "" ||
		req.CertIssuedAt != nil || req.CertExpiresAt != nil || req.CertLogoURL != "" || req.FactoryTourURL != ""
	if hasCertField {
		certFields := service.OrgCertUpdateFields{
			Certified:      req.Certified,
			CertType:       req.CertType,
			CertNo:         req.CertNo,
			CertIssuedAt:   req.CertIssuedAt,
			CertExpiresAt:  req.CertExpiresAt,
			CertLogoURL:    req.CertLogoURL,
			FactoryTourURL: req.FactoryTourURL,
		}
		if err := h.orgCertSvc.UpdateCert(id, adminIDOf(c), certFields); err != nil {
			mapServiceError(c, err)
			return
		}
	}

	if len(basicChanges) == 0 && !hasCertField {
		response.BadRequest(c, "nothing to update")
		return
	}
	response.Success(c, gin.H{"id": id, "updated": true})
}

// Delete soft-disables an organization (status -> INACTIVE).
func (h *OrganizationHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "missing organization id")
		return
	}
	if err := h.orgRepo.Update(id, map[string]interface{}{"status": "INACTIVE"}); err != nil {
		response.InternalError(c, "failed to delete organization")
		return
	}
	response.Success(c, gin.H{"id": id, "deleted": true})
}
