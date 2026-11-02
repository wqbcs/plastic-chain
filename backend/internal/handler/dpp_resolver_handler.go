package handler

// DPPResolverHandler GS1 Digital Link 解析端点。
// 本文件由 stub_handlers.go 按域拆分而来（纯机械移动，零行为变化）。
import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/plastic-chain/backend/pkg/gs1"
	"github.com/plastic-chain/backend/pkg/response"
)

// DPPResolverHandler resolves GS1 Digital Link URIs.
type DPPResolverHandler struct {
	svc service.BatchPassportService
}

// NewDPPResolverHandler creates a new DPPResolverHandler.
func NewDPPResolverHandler(svc service.BatchPassportService) *DPPResolverHandler {
	return &DPPResolverHandler{svc: svc}
}

// Resolve resolves a GS1 Digital Link (wildcard path) to its passport.
//
// 兼容两种形态（app.go 注册注释的既定契约）：
//   - 完整 URI：/resolve/https%3A%2F%2Fid.example.eu%2F01%2F...（客户端整体转义）
//   - 紧凑段：  /resolve/01/1234567890123/10/BATCH-001（QR 扫码直出）
//
// 有批次号（AI 10）按批次精确查 Get；仅 GTIN 时按产品查 ReadDPPByProductID。
// ADR-025 首批切片。
func (h *DPPResolverHandler) Resolve(c *gin.Context) {
	raw := strings.TrimPrefix(c.Param("uri"), "/")
	if raw == "" {
		response.BadRequest(c, "uri is required")
		return
	}
	// 紧凑段补一个占位域名，统一交给标准解析器（解析器要求 https 前缀）。
	toParse := raw
	if !strings.HasPrefix(raw, "https://") {
		toParse = "https://resolver.local/" + raw
	}
	parsed, err := gs1.ParseGS1DigitalLink(toParse)
	if err != nil {
		response.BadRequest(c, "invalid GS1 Digital Link: "+err.Error())
		return
	}

	var gtin, batchNo string
	for _, comp := range parsed.Components {
		switch comp.AI {
		case gs1.AITagGTIN:
			gtin = comp.Value
		case gs1.AITagBatch:
			batchNo = comp.Value
		}
	}
	if gtin == "" {
		response.BadRequest(c, "missing GTIN (AI 01) in link")
		return
	}
	if h.svc == nil {
		response.InternalError(c, "batch passport service unavailable")
		return
	}

	var view *service.BatchPassportView
	if batchNo != "" {
		view, err = h.svc.Get(batchNo)
	} else {
		view, err = h.svc.ReadDPPByProductID(gtin)
	}
	if err != nil {
		if err == errcode.ErrNotFound {
			response.NotFound(c, "passport not found")
			return
		}
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, gin.H{
		"batch_no": view.BatchNo,
		"gtin":     gtin,
		"dpp":      view,
	})
}
