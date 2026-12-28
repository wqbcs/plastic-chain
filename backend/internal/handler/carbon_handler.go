package handler

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/response"
)

// CarbonHandler manages carbon-emission/reduction coefficients (CO-4) from the
// admin console: list / upsert / import (quarterly LCA sync) / export.
// It also serves the public CO-6 equivalence endpoint.
type CarbonHandler struct {
	svc        service.CarbonService
	carbonRepo *repository.CarbonRepository
}

// NewCarbonHandler builds a CarbonHandler.
func NewCarbonHandler(svc service.CarbonService, carbonRepo *repository.CarbonRepository) *CarbonHandler {
	return &CarbonHandler{svc: svc, carbonRepo: carbonRepo}
}

// List returns every coefficient in force, with provenance.
//
// 用 EffectiveList 而不是 List：库里没配置行时，后台仍须看到内置回退因子——
// 那些正是此刻参与碳减排计算的值（见 service.EffectiveList 的注释）。
//
//	GET /api/v1/admin/carbon-coefficients
func (h *CarbonHandler) List(c *gin.Context) {
	coeffs, err := h.svc.EffectiveList()
	if err != nil {
		response.InternalError(c, "failed to list coefficients")
		return
	}
	response.Success(c, gin.H{"coefficients": coeffs})
}

// Upsert inserts or updates a single coefficient. The material_type may come
// from the body or the :material path param (PUT form).
//
//	POST /api/v1/admin/carbon-coefficients
//	PUT  /api/v1/admin/carbon-coefficients/:material
func (h *CarbonHandler) Upsert(c *gin.Context) {
	var coeff model.CarbonCoefficient
	if err := c.ShouldBindJSON(&coeff); err != nil {
		response.BadRequest(c, "invalid body")
		return
	}
	if coeff.MaterialType == "" {
		if m := c.Param("material"); m != "" {
			coeff.MaterialType = m
		}
	}
	if coeff.MaterialType == "" {
		response.BadRequest(c, "material_type is required")
		return
	}
	if err := h.svc.Upsert(&coeff); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, gin.H{"coefficient": coeff})
}

// Import validates and upserts a batch of coefficients (quarterly LCA sync).
// Accepts a JSON array; CSV ingestion is a P2 follow-up.
//
//	POST /api/v1/admin/carbon-coefficients/import
func (h *CarbonHandler) Import(c *gin.Context) {
	var rows []model.CarbonCoefficient
	if err := c.ShouldBindJSON(&rows); err != nil {
		response.BadRequest(c, "invalid import body (expect a JSON array)")
		return
	}
	count, err := h.svc.Import(rows)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, gin.H{"imported": count})
}

// Export returns the current coefficient set (admin download).
//
//	GET /api/v1/admin/carbon-coefficients/export
func (h *CarbonHandler) Export(c *gin.Context) {
	coeffs, err := h.svc.Export()
	if err != nil {
		response.InternalError(c, "export failed")
		return
	}
	c.Header("Content-Type", "application/json")
	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    gin.H{"coefficients": coeffs},
	})
}

// Methodology returns the public carbon methodology disclosure (CO-5).
// Active coefficients with full provenance, boundary, and uncertainty info.
//
//	GET /api/v1/carbon/methodology
//	GET /open/carbon/methodology  (via open handler)
func (h *CarbonHandler) Methodology(c *gin.Context) {
	coeffs, err := h.svc.ListMethodology()
	if err != nil {
		response.InternalError(c, "failed to list methodology")
		return
	}
	response.Success(c, gin.H{
		"methodology":  "简化排放因子法",
		"disclaimer":   "本平台采用简化排放因子法，非完整生命周期评价（LCA），所得数值不等同于 CCER 等可交易碳资产",
		"coefficients": coeffs,
	})
}

// Equivalents returns carbon reduction equivalences for the given kgCO2e.
// GET /api/v1/carbon/equivalents?carbon_kg=3.2
func (h *CarbonHandler) Equivalents(c *gin.Context) {
	carbonKgStr := c.Query("carbon_kg")
	if carbonKgStr == "" {
		response.BadRequest(c, "carbon_kg is required")
		return
	}
	var carbonKg float64
	if _, err := fmt.Sscanf(carbonKgStr, "%f", &carbonKg); err != nil || carbonKg < 0 {
		response.BadRequest(c, "invalid carbon_kg")
		return
	}

	eqs, err := h.carbonRepo.ListEquivalences()
	if err != nil {
		response.InternalError(c, "failed to list equivalences")
		return
	}

	type EquivalenceResult struct {
		Name       string  `json:"name"`
		Unit       string  `json:"unit"`
		Factor     float64 `json:"factor"`
		Value      float64 `json:"value"`
		SourceName string  `json:"source_name"`
		SourceURL  string  `json:"source_url"`
		Version    string  `json:"version"`
	}

	results := make([]EquivalenceResult, 0, len(eqs))
	for _, eq := range eqs {
		if eq.Factor <= 0 {
			continue
		}
		results = append(results, EquivalenceResult{
			Name:       eq.Name,
			Unit:       eq.Unit,
			Factor:     eq.Factor,
			Value:      carbonKg / eq.Factor,
			SourceName: eq.SourceName,
			SourceURL:  eq.SourceURL,
			Version:    eq.Version,
		})
	}

	response.Success(c, gin.H{"equivalents": results})
}
