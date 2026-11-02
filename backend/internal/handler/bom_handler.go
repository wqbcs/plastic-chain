package handler

// BOMHandler BOM 解析/校验/组成分析端点。
// 本文件由 stub_handlers.go 按域拆分而来（纯机械移动，零行为变化）。
import (
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/service/bom"
	"github.com/plastic-chain/backend/pkg/response"
)

// BOMHandler manages BOM parsing and composition.
type BOMHandler struct {
	svc bom.Service
}

// NewBOMHandler creates a new BOMHandler.
func NewBOMHandler(svc bom.Service) *BOMHandler {
	return &BOMHandler{svc: svc}
}

// bomTenantID 取租户/组织维度：admin JWT 不携带 org，显式经 query 传入（默认 0=全局）。
func bomTenantID(c *gin.Context) uint64 {
	id, _ := strconv.ParseUint(c.DefaultQuery("tenant_id", "0"), 10, 64)
	return id
}

// bomPage 解析分页参数（默认 page=1,size=20，上限 100）。
func bomPage(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page <= 0 {
		page = 1
	}
	if size <= 0 || size > 100 {
		size = 20
	}
	return page, size
}

func (h *BOMHandler) ParseCSV(c *gin.Context) {
	if h.svc == nil {
		response.InternalError(c, "bom service unavailable")
		return
	}
	data, err := io.ReadAll(c.Request.Body)
	if err != nil || len(data) == 0 {
		response.BadRequest(c, "request body (CSV bytes) is required")
		return
	}
	result, err := h.svc.ParseCSV(data, bomTenantID(c), c.Query("product_name"), c.Query("sku"))
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, result)
}

func (h *BOMHandler) ParseJSON(c *gin.Context) {
	if h.svc == nil {
		response.InternalError(c, "bom service unavailable")
		return
	}
	data, err := io.ReadAll(c.Request.Body)
	if err != nil || len(data) == 0 {
		response.BadRequest(c, "request body (JSON bytes) is required")
		return
	}
	result, err := h.svc.ParseJSON(data, bomTenantID(c), c.Query("product_name"), c.Query("sku"))
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, result)
}

func (h *BOMHandler) ValidateAndSaveBOM(c *gin.Context) {
	if h.svc == nil {
		response.InternalError(c, "bom service unavailable")
		return
	}
	var req struct {
		Result       bom.ParsingResult `json:"result" binding:"required"`
		ProductName  string            `json:"product_name"`
		SKU          string            `json:"sku"`
		SourceFile   string            `json:"source_file"`
		SourceFormat string            `json:"source_format"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body: result is required")
		return
	}
	doc, err := h.svc.ValidateAndSave(&req.Result, bomTenantID(c), req.ProductName, req.SKU, req.SourceFile, req.SourceFormat)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	c.JSON(http.StatusCreated, gin.H{"code": 0, "data": doc})
}

func (h *BOMHandler) ValidateBOMItems(c *gin.Context) {
	if h.svc == nil {
		response.InternalError(c, "bom service unavailable")
		return
	}
	var items []bom.BOMItem
	if err := c.ShouldBindJSON(&items); err != nil {
		response.BadRequest(c, "invalid request body: BOMItem array is required")
		return
	}
	response.Success(c, gin.H{"errors": h.svc.ValidateBOMItems(items)})
}

func (h *BOMHandler) ListBOMs(c *gin.Context) {
	if h.svc == nil {
		response.InternalError(c, "bom service unavailable")
		return
	}
	page, size := bomPage(c)
	docs, total, err := h.svc.ListBOMs(bomTenantID(c), page, size)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, gin.H{"items": docs, "total": total, "page": page, "page_size": size})
}

func (h *BOMHandler) GetBOM(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "valid id is required")
		return
	}
	if h.svc == nil {
		response.InternalError(c, "bom service unavailable")
		return
	}
	doc, err := h.svc.GetBOM(id)
	if err != nil {
		response.NotFound(c, err.Error())
		return
	}
	response.Success(c, doc)
}

func (h *BOMHandler) DeleteBOM(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "valid id is required")
		return
	}
	if h.svc == nil {
		response.InternalError(c, "bom service unavailable")
		return
	}
	if err := h.svc.DeleteBOM(id); err != nil {
		response.NotFound(c, err.Error())
		return
	}
	response.Success(c, gin.H{"deleted": true})
}

func (h *BOMHandler) ComputeComposition(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "valid id is required")
		return
	}
	if h.svc == nil {
		response.InternalError(c, "bom service unavailable")
		return
	}
	comp, err := h.svc.ComputeComposition(id)
	if err != nil {
		response.NotFound(c, err.Error())
		return
	}
	response.Success(c, comp)
}

func (h *BOMHandler) ListCompositions(c *gin.Context) {
	if h.svc == nil {
		response.InternalError(c, "bom service unavailable")
		return
	}
	page, size := bomPage(c)
	list, total, err := h.svc.ListCompositions(bomTenantID(c), page, size)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, gin.H{"items": list, "total": total, "page": page, "page_size": size})
}
