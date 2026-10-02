package handler

import (
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/response"
)

// CompetitionHandler serves competition submission artifacts.
type CompetitionHandler struct {
	svc             *service.EvidenceService
	coverageSvc     *service.CoverageService
	applicationSvc  *service.ApplicationService
	talentSvc       *service.TalentService
	ipSvc           *service.IPService
	evSvc           *service.ExternalEvidenceService
	pitchSvc        *service.PitchService
	reconSvc        *service.ReconciliationService
}

// NewCompetitionHandler builds a CompetitionHandler.
func NewCompetitionHandler(
	svc *service.EvidenceService,
	coverageSvc *service.CoverageService,
	applicationSvc *service.ApplicationService,
	talentSvc *service.TalentService,
	ipSvc *service.IPService,
	evSvc *service.ExternalEvidenceService,
	pitchSvc *service.PitchService,
	reconSvc *service.ReconciliationService,
) *CompetitionHandler {
	return &CompetitionHandler{
		svc:            svc,
		coverageSvc:    coverageSvc,
		applicationSvc: applicationSvc,
		talentSvc:      talentSvc,
		ipSvc:          ipSvc,
		evSvc:          evSvc,
		pitchSvc:       pitchSvc,
		reconSvc:       reconSvc,
	}
}

// EvidencePackage streams a ZIP bundle (5-sheet workbook + methodology +
// checklist) covering the reporting window. Intended for 挑战杯 / 互联网+
// submission evidence packs.
//
//	GET /api/v1/admin/competition/evidence-package?start=2026-01-01&end=2026-08-10&contest=互联网+
func (h *CompetitionHandler) EvidencePackage(c *gin.Context) {
	const layout = "2006-01-02"
	end := time.Now()
	start := time.Now().AddDate(0, 0, -30)
	if v := c.Query("end"); v != "" {
		if t, err := time.Parse(layout, v); err == nil {
			end = t
		}
	}
	if v := c.Query("start"); v != "" {
		if t, err := time.Parse(layout, v); err == nil {
			start = t
		}
	}
	if start.After(end) {
		start, end = end, start
	}

	pkg, err := h.svc.BuildPackage(start, end, c.Query("contest"))
	if err != nil {
		response.InternalError(c, "failed to build evidence package")
		return
	}
	c.Header("Content-Type", "application/zip")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", pkg.Filename))
	c.Data(http.StatusOK, "application/zip", pkg.Bytes)
}

// CoverageMatrix returns the S2 coverage matrix as JSON.
func (h *CompetitionHandler) CoverageMatrix(c *gin.Context) {
	const layout = "2006-01-02"
	end := time.Now()
	start := time.Now().AddDate(0, 0, -30)
	if v := c.Query("end"); v != "" {
		if t, err := time.Parse(layout, v); err == nil {
			end = t
		}
	}
	if v := c.Query("start"); v != "" {
		if t, err := time.Parse(layout, v); err == nil {
			start = t
		}
	}
	if start.After(end) {
		start, end = end, start
	}
	matrix, err := h.coverageSvc.BuildMatrix(start, end)
	if err != nil {
		response.InternalError(c, fmt.Sprintf("failed to build coverage matrix: %v", err))
		return
	}
	response.Success(c, gin.H{"matrix": matrix})
}

// ApplicationSheet returns the S1 application data sheet as JSON.
func (h *CompetitionHandler) ApplicationSheet(c *gin.Context) {
	const layout = "2006-01-02"
	end := time.Now()
	start := time.Now().AddDate(0, 0, -30)
	if v := c.Query("end"); v != "" {
		if t, err := time.Parse(layout, v); err == nil {
			end = t
		}
	}
	if v := c.Query("start"); v != "" {
		if t, err := time.Parse(layout, v); err == nil {
			start = t
		}
	}
	if start.After(end) {
		start, end = end, start
	}
	sheet, err := h.applicationSvc.BuildSheet(start, end, c.Query("contest"))
	if err != nil {
		response.InternalError(c, fmt.Sprintf("failed to build application sheet: %v", err))
		return
	}
	response.Success(c, gin.H{"sheet": sheet})
}

// TalentReport returns the S6 talent/育人成效 report as JSON.
func (h *CompetitionHandler) TalentReport(c *gin.Context) {
	const layout = "2006-01-02"
	end := time.Now()
	start := time.Now().AddDate(0, 0, -30)
	if v := c.Query("end"); v != "" {
		if t, err := time.Parse(layout, v); err == nil {
			end = t
		}
	}
	if v := c.Query("start"); v != "" {
		if t, err := time.Parse(layout, v); err == nil {
			start = t
		}
	}
	if start.After(end) {
		start, end = end, start
	}
	report, err := h.talentSvc.BuildReport(start, end)
	if err != nil {
		response.InternalError(c, fmt.Sprintf("failed to build talent report: %v", err))
		return
	}
	response.Success(c, gin.H{"report": report})
}

// IPLedger returns the S3 IP ledger as JSON.
func (h *CompetitionHandler) IPLedger(c *gin.Context) {
	ledger, err := h.ipSvc.BuildLedger()
	if err != nil {
		response.InternalError(c, fmt.Sprintf("failed to build IP ledger: %v", err))
		return
	}
	response.Success(c, gin.H{"ledger": ledger})
}

// EvidenceLedger returns the S4 external evidence ledger as JSON.
func (h *CompetitionHandler) EvidenceLedger(c *gin.Context) {
	ledger, err := h.evSvc.BuildLedger()
	if err != nil {
		response.InternalError(c, fmt.Sprintf("failed to build evidence ledger: %v", err))
		return
	}
	response.Success(c, gin.H{"ledger": ledger})
}

// PitchSheet returns the S5 pitch deck data as JSON.
func (h *CompetitionHandler) PitchSheet(c *gin.Context) {
	const layout = "2006-01-02"
	end := time.Now()
	start := time.Now().AddDate(0, 0, -30)
	if v := c.Query("end"); v != "" {
		if t, err := time.Parse(layout, v); err == nil {
			end = t
		}
	}
	if v := c.Query("start"); v != "" {
		if t, err := time.Parse(layout, v); err == nil {
			start = t
		}
	}
	if start.After(end) {
		start, end = end, start
	}
	sheet, err := h.pitchSvc.BuildSheet(start, end, c.Query("contest"))
	if err != nil {
		response.InternalError(c, fmt.Sprintf("failed to build pitch sheet: %v", err))
		return
	}
	response.Success(c, gin.H{"sheet": sheet})
}

// Reconciliation returns the S7 reconciliation statement as JSON.
func (h *CompetitionHandler) Reconciliation(c *gin.Context) {
	const layout = "2006-01-02"
	end := time.Now()
	start := time.Now().AddDate(0, 0, -30)
	if v := c.Query("end"); v != "" {
		if t, err := time.Parse(layout, v); err == nil {
			end = t
		}
	}
	if v := c.Query("start"); v != "" {
		if t, err := time.Parse(layout, v); err == nil {
			start = t
		}
	}
	if start.After(end) {
		start, end = end, start
	}
	stmt, err := h.reconSvc.BuildStatement(start, end)
	if err != nil {
		response.InternalError(c, fmt.Sprintf("failed to build reconciliation: %v", err))
		return
	}
	response.Success(c, gin.H{"statement": stmt})
}
