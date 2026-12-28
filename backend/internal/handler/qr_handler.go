package handler

// QRHandler 批次/件级 DPP 二维码生成端点。
// 本文件由 stub_handlers.go 按域拆分而来（纯机械移动，零行为变化）。
import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/plastic-chain/backend/pkg/gs1"
	"github.com/plastic-chain/backend/pkg/response"
	"github.com/skip2/go-qrcode"
)

// QRHandler generates QR codes for DPPs.
type QRHandler struct {
	svc service.BatchPassportService
}

// NewQRHandler creates a new QRHandler.
func NewQRHandler(svc service.BatchPassportService) *QRHandler {
	return &QRHandler{svc: svc}
}

// GenerateBatchQR generates a QR code for a batch.
func (h *QRHandler) GenerateBatchQR(c *gin.Context) {
	batchNo := c.Param("batch_no")
	if batchNo == "" {
		response.NotFound(c, "batch_no is required")
		return
	}
	v, err := h.svc.Get(batchNo)
	if err != nil {
		if err == errcode.ErrNotFound {
			response.NotFound(c, "passport not found")
			return
		}
		response.InternalError(c, err.Error())
		return
	}

	// Generate QR code with the DPP URI
	gtin := v.ProductID
	if gtin == "" {
		response.BadRequest(c, "product_id (GTIN) is required for QR code")
		return
	}

	qrContent := fmt.Sprintf("https://id.example.eu/01/%s/254/%s", gtin, batchNo)
	png, err := qrcode.Encode(qrContent, qrcode.Medium, 256)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}

	c.Header("Content-Type", "image/png")
	c.Data(http.StatusOK, "image/png", png)
}

// GenerateLinkQR 为「平台分享链接」出码（当前只用于碳分享落地页 /share/carbon/:token）。
//
// 为什么不复用 GenerateBatchQR：那条链路的内容是写死的 GS1 Digital Link（GTIN/Batch/Serial），
// 与分享链接不是同一件事；把两者塞进一个端点会让 DPP 契约含糊。
//
// 为什么必须限域：这是公开端点，若放开任意 content，等于对外提供一个开放二维码生成器
// 并被拿去印别的站点的码。只接受 http(s) 且路径落在 /share/ 前缀下的地址。
func (h *QRHandler) GenerateLinkQR(c *gin.Context) {
	raw := strings.TrimSpace(c.Query("content"))
	if raw == "" {
		response.BadRequest(c, "content is required")
		return
	}
	// 512 是「够长的分享链接」与「不进二维码容量上限」之间的安全值
	if len(raw) > 512 {
		response.BadRequest(c, "content too long")
		return
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		response.BadRequest(c, "content must be an absolute http(s) URL")
		return
	}
	if !strings.HasPrefix(u.Path, "/share/") {
		// response.Error 的第二参是 HTTP status，不能把业务码 2007 当状态码传进去
		c.JSON(http.StatusForbidden, gin.H{
			"code":    errcode.ForbiddenAccess,
			"message": "only platform share links can be encoded",
			"data":    nil,
		})
		return
	}
	png, err := qrcode.Encode(raw, qrcode.Medium, 256)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	c.Header("Cache-Control", "public, max-age=86400")
	c.Data(http.StatusOK, "image/png", png)
}

//
// 与 GenerateBatchQR 同一响应形态（image/png），但链接带 AI 21 序列号——
// 件级一码是 ESPR item-level 粒度的载体。serial 经 query 或 JSON body 传入。
// ADR-025 首批切片。
func (h *QRHandler) GenerateItemQR(c *gin.Context) {
	batchNo := c.Param("batch_no")
	if batchNo == "" {
		response.BadRequest(c, "batch_no is required")
		return
	}
	serial := c.Query("serial")
	if serial == "" {
		var body struct {
			Serial string `json:"serial"`
		}
		if err := c.ShouldBindJSON(&body); err == nil {
			serial = body.Serial
		}
	}
	if serial == "" {
		response.BadRequest(c, "serial is required (query 或 JSON body)")
		return
	}
	if h.svc == nil {
		response.InternalError(c, "batch passport service unavailable")
		return
	}
	v, err := h.svc.Get(batchNo)
	if err != nil {
		if err == errcode.ErrNotFound {
			response.NotFound(c, "passport not found")
			return
		}
		response.InternalError(c, err.Error())
		return
	}
	if v.ProductID == "" {
		response.BadRequest(c, "product_id (GTIN) is required for QR code")
		return
	}

	link, err := gs1.BuildGS1DigitalLink("id.example.eu", []gs1.Component{
		{AI: gs1.AITagGTIN, Value: v.ProductID},
		{AI: gs1.AITagBatch, Value: batchNo},
		{AI: gs1.AITagSerial, Value: serial},
	})
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	png, err := qrcode.Encode(link, qrcode.Medium, 256)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	c.Data(http.StatusOK, "image/png", png)
}
