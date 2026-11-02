package handler

// QRHandler 批次/件级 DPP 二维码生成端点。
// 本文件由 stub_handlers.go 按域拆分而来（纯机械移动，零行为变化）。
import (
	"fmt"
	"net/http"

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

// GenerateItemQR generates a QR code for a single item (batch_no + serial).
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
