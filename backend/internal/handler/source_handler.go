package handler

import (
	"errors"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/plastic-chain/backend/pkg/response"
)

// SourceHandler handles traceability HTTP endpoints
type SourceHandler struct {
	productRepo *repository.ProductRepository
	sourceSvc   *service.SourceProductService
}

// NewSourceHandler builds a SourceHandler backed by a repository + the source
// aggregation service (R12 CO-3).
func NewSourceHandler(productRepo *repository.ProductRepository, sourceSvc *service.SourceProductService) *SourceHandler {
	return &SourceHandler{productRepo: productRepo, sourceSvc: sourceSvc}
}

// GetSource retrieves the full aggregated traceability view for a product code:
// { product, timeline, producer } (PRD contract; docs/R12-co3-ARCHITECTURE.md §8.1).
func (h *SourceHandler) GetSource(c *gin.Context) {
	code := c.Param("code")

	view, err := h.sourceSvc.GetSourceProduct(code)
	if err != nil {
		if errors.Is(err, errcode.ErrNotFound) {
			response.NotFound(c, "product not found")
			return
		}
		response.InternalError(c, "failed to get source")
		return
	}

	response.Success(c, view)
}

// GeneratePoster generates a share poster for a product
func (h *SourceHandler) GeneratePoster(c *gin.Context) {
	idStr := c.Param("id")
	id, _ := strconv.ParseUint(idStr, 10, 64)

	if id == 0 {
		response.BadRequest(c, "missing product ID")
		return
	}

	response.Success(c, gin.H{"poster_url": "/posters/product_" + strconv.FormatUint(id, 10) + ".png"})
}
