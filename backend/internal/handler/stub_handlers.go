package handler

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/internal/service/bom"
	"github.com/plastic-chain/backend/internal/service/carbon_asset"
	"github.com/plastic-chain/backend/internal/service/erp"
	"github.com/plastic-chain/backend/internal/service/gamification"
	"github.com/plastic-chain/backend/internal/service/marketplace"
	"github.com/plastic-chain/backend/internal/service/saas"
	"github.com/plastic-chain/backend/internal/service/scenario"
	"github.com/plastic-chain/backend/internal/service/supplier"
	"github.com/plastic-chain/backend/internal/service/treeproject"
	"github.com/plastic-chain/backend/pkg/carbonhub"
	"github.com/plastic-chain/backend/pkg/eidas"
	"github.com/plastic-chain/backend/pkg/gs1"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/plastic-chain/backend/pkg/response"
	"github.com/skip2/go-qrcode"
	"golang.org/x/text/language"
)

// BatchPassportHandler handles DPP batch passport CRUD operations.
type BatchPassportHandler struct {
	svc      service.BatchPassportService
	eidasMgr *eidas.Manager
}

// NewBatchPassportHandler creates a new BatchPassportHandler.
func NewBatchPassportHandler(svc service.BatchPassportService, eidasMgr *eidas.Manager) *BatchPassportHandler {
	return &BatchPassportHandler{svc: svc, eidasMgr: eidasMgr}
}

// ListByOrg returns all passports for an organization.
// org_id 显式经 query 传入（admin JWT 不携带组织维度，见 ADR-025 批次二）。
func (h *BatchPassportHandler) ListByOrg(c *gin.Context) {
	orgID, err := strconv.ParseUint(c.Query("org_id"), 10, 64)
	if err != nil || orgID == 0 {
		response.BadRequest(c, "org_id query param is required")
		return
	}
	if h.svc == nil {
		response.InternalError(c, "batch passport service unavailable")
		return
	}
	list, err := h.svc.ListByOrg(orgID)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, gin.H{"passports": list})
}

// Get returns a single passport by batch number.
func (h *BatchPassportHandler) Get(c *gin.Context) {
	batchNo := c.Param("batch_no")
	if batchNo == "" {
		response.BadRequest(c, "batch_no is required")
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
	response.Success(c, gin.H{"dpp": v})
}

// UpdateCompliance updates compliance metadata.
func (h *BatchPassportHandler) UpdateCompliance(c *gin.Context) {
	batchNo := c.Param("batch_no")
	if batchNo == "" {
		response.BadRequest(c, "batch_no is required")
		return
	}
	var updates map[string]interface{}
	if err := c.ShouldBindJSON(&updates); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	if err := h.svc.UpdateCompliance(batchNo, updates); err != nil {
		if err == errcode.ErrNotFound {
			response.NotFound(c, "passport not found")
			return
		}
		response.InternalError(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 0, "message": "compliance updated"})
}

// RegisterDPP registers a passport to the EU DPP registry.
func (h *BatchPassportHandler) RegisterDPP(c *gin.Context) {
	batchNo := c.Param("batch_no")
	if batchNo == "" {
		response.BadRequest(c, "batch_no is required")
		return
	}
	if h.svc == nil {
		response.InternalError(c, "batch passport service unavailable")
		return
	}
	registryID, err := h.svc.RegisterDPP(batchNo)
	if err != nil {
		if err == errcode.ErrNotFound {
			response.NotFound(c, "passport not found")
			return
		}
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, gin.H{"registry_id": registryID})
}

// GetDPP returns the DPP data for a batch.
func (h *BatchPassportHandler) GetDPP(c *gin.Context) {
	batchNo := c.Param("batch_no")
	if batchNo == "" {
		response.NotFound(c, "batch_no is required")
		return
	}

	// QR code generation: check for /qr suffix
	if strings.HasSuffix(batchNo, "/qr") {
		batchNo = strings.TrimSuffix(batchNo, "/qr")
		h.generateQR(c, batchNo)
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

	// Localize based on Accept-Language header or ?lang= query param
	lang := c.Query("lang")
	if lang == "" {
		lang = c.GetHeader("Accept-Language")
	}
	if lang != "" {
		tag, err := language.Parse(lang)
		if err == nil {
			service.LocalizeView(v, tag)
		}
	}

	// Apply view-based redaction
	if view := c.Query("view"); view != "" {
		v = h.redactView(v, view)
	}

	c.JSON(http.StatusOK, gin.H{"code": 0, "data": gin.H{"dpp": v}})
}

// generateQR generates a QR code PNG for the batch.
func (h *BatchPassportHandler) generateQR(c *gin.Context, batchNo string) {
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

// redactView applies field redaction based on viewer role.
func (h *BatchPassportHandler) redactView(v *service.BatchPassportView, view string) *service.BatchPassportView {
	// Deep copy to avoid modifying the original
	redacted := *v

	switch view {
	case "recycler":
		// Recycler view: hide seal, cert, compliance boundary
		redacted.SealHash = ""
		redacted.CertNo = ""
		redacted.Certified = nil
		redacted.Boundary = ""
		redacted.EidasSealHash = ""
	case "consumer":
		// Consumer view: minimal fields only
		redacted.SealHash = ""
		redacted.CertNo = ""
		redacted.Certified = nil
		redacted.Boundary = ""
		redacted.GeoScope = ""
		redacted.Algo = ""
		redacted.EidasSealHash = ""
		redacted.StandardVersion = ""
		redacted.PcrReference = ""
		redacted.UncertaintyNote = ""
		redacted.CutoffNote = ""
		redacted.AllocationMethod = ""
		redacted.PrimaryDataPct = 0
		redacted.TemporalScope = ""
		redacted.BiogenicCarbonKg = 0
		// Ensure status_display is present for consumer
		if redacted.StatusDisplay == "" {
			redacted.StatusDisplay = redacted.Status
		}
	}

	return &redacted
}

// ReadDPPByProductID returns DPP by product ID.
func (h *BatchPassportHandler) ReadDPPByProductID(c *gin.Context) {
	productID := c.Param("product_id")
	if productID == "" {
		response.BadRequest(c, "product_id is required")
		return
	}
	if h.svc == nil {
		response.InternalError(c, "batch passport service unavailable")
		return
	}
	v, err := h.svc.ReadDPPByProductID(productID)
	if err != nil {
		if err == errcode.ErrNotFound {
			response.NotFound(c, "passport not found")
			return
		}
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, gin.H{"dpp": v})
}

// SearchDPPs returns paginated DPP search results.
// 入参：org_id（必填）、last_id（游标，0 首页）、limit（默认 20，上限 100）。
func (h *BatchPassportHandler) SearchDPPs(c *gin.Context) {
	orgID, err := strconv.ParseUint(c.Query("org_id"), 10, 64)
	if err != nil || orgID == 0 {
		response.BadRequest(c, "org_id query param is required")
		return
	}
	lastID, _ := strconv.ParseUint(c.DefaultQuery("last_id", "0"), 10, 64)
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if h.svc == nil {
		response.InternalError(c, "batch passport service unavailable")
		return
	}
	list, nextID, total, err := h.svc.SearchDPPs(orgID, lastID, limit)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, gin.H{"items": list, "next_id": nextID, "total": total})
}

// ResolveGS1DPP resolves a GS1 Digital Link URI.
func (h *BatchPassportHandler) ResolveGS1DPP(c *gin.Context) {
	uri := c.Query("uri")
	if uri == "" {
		response.BadRequest(c, "uri is required")
		return
	}
	// Validate URI format - must be HTTPS
	if !strings.HasPrefix(uri, "https://") {
		response.BadRequest(c, "URI must use HTTPS")
		return
	}
	// Extract GTIN from URI - must contain /01/ segment
	if !strings.Contains(uri, "/01/") {
		response.BadRequest(c, "missing GTIN in URI")
		return
	}
	// Parse GTIN from URI pattern: https://id.example.eu/01/{GTIN}/...
	parts := strings.Split(uri, "/01/")
	if len(parts) < 2 {
		response.BadRequest(c, "invalid GTIN format")
		return
	}
	gtin := strings.SplitN(parts[1], "/", 2)[0]
	if gtin == "" {
		response.BadRequest(c, "missing GTIN")
		return
	}
	// Look up DPP by product ID (GTIN)
	dpp, err := h.svc.ReadDPPByProductID(gtin)
	if err != nil {
		if err == errcode.ErrNotFound {
			response.NotFound(c, "passport not found")
			return
		}
		response.InternalError(c, err.Error())
		return
	}
	// Extract batch_no from DPP
	batchNo := dpp.BatchNo
	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"dpp":      dpp,
			"gtin":     gtin,
			"batch_no": batchNo,
		},
	})
}

// VerifyEIDASSeal reports the eIDAS verdict for one passport.
//
// Two deliberate design properties:
//
//  1. Everything is read server-side. The client supplies nothing but the
//     batch number — an earlier revision accepted seal_hash/payload_hash
//     from the request body, i.e. the caller could choose the exact values
//     being "verified", which is not verification.
//  2. The verdict is tri-state (ok / fail / indeterminate / absent). A seal
//     that cannot be checked is never reported as valid, and content_valid /
//     conformance_status are taken from the real checks instead of being
//     hard-coded green.
func (h *BatchPassportHandler) VerifyEIDASSeal(c *gin.Context) {
	if h.eidasMgr == nil || !h.eidasMgr.Enabled() {
		response.Error(c, http.StatusServiceUnavailable, "eIDAS service unavailable")
		return
	}
	batchNo := c.Param("batch_no")
	if batchNo == "" {
		response.BadRequest(c, "batch_no is required")
		return
	}
	result, err := h.svc.VerifyDPP(batchNo)
	if err != nil {
		if err == errcode.ErrNotFound {
			response.NotFound(c, "passport not found")
			return
		}
		response.InternalError(c, err.Error())
		return
	}
	if result == nil {
		response.InternalError(c, "verification produced no result")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"dpp":                result.DPP,
			"seal_valid":         result.SealValid,
			"seal_algo":          result.SealAlgo,
			"eidas_valid":        result.EIDASValid,
			"eidas_status":       result.EIDASStatus,
			"content_valid":      result.ContentValid,
			"conformance_status": result.ConformanceStatus,
			"conformance_errors": result.ConformanceErrors,
		},
	})
}

// GetDPPJSONLD returns the passport as a JSON-LD document (S26).
//
// 内容协商：Accept 含 application/ld+json 时以 JSON-LD 直出（顶层 @context/@type），
// 否则回落为统一信封的普通 JSON（向后兼容）。ADR-025 首批切片。
func (h *BatchPassportHandler) GetDPPJSONLD(c *gin.Context) {
	batchNo := c.Param("batch_no")
	if batchNo == "" {
		response.BadRequest(c, "batch_no is required")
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

	doc := buildDPPJSONLD(v)
	if strings.Contains(c.GetHeader("Accept"), "application/ld+json") {
		// 预置 Content-Type：gin 的 JSON Render 尊重已设置的头部（不会覆盖）。
		c.Header("Content-Type", "application/ld+json; charset=utf-8")
		c.JSON(http.StatusOK, doc)
		return
	}
	response.Success(c, doc)
}

// buildDPPJSONLD 把护照视图组装为 JSON-LD 文档。
// @context 引用真实发布的词表 IRI（GS1 Web Vocabulary + schema.org）——
// 这是「数据形态对齐」，不是宣称通过任何官方认证（防漂绿式虚标合规）。
func buildDPPJSONLD(v *service.BatchPassportView) map[string]interface{} {
	doc := map[string]interface{}{
		"@context": map[string]interface{}{
			"dpp":    "https://gs1.org/voc/",
			"schema": "https://schema.org/",
		},
		"@type":                "dpp:DigitalProductPassport",
		"batch_no":             v.BatchNo,
		"product_name":         v.ProductName,
		"material_type":        v.MaterialType,
		"recycled_content_pct": v.RecycledContentPct,
		"carbon_footprint_kg":  v.CarbonFootprintKg,
		"status":               v.Status,
	}
	if v.ProductID != "" {
		doc["gtin"] = v.ProductID
	}
	if v.RegistryID != "" {
		doc["registry_id"] = v.RegistryID
	}
	if v.Certified != nil {
		doc["certified"] = *v.Certified
	}
	if v.CertNo != "" {
		doc["cert_no"] = v.CertNo
	}
	if v.CertType != "" {
		doc["cert_type"] = v.CertType
	}
	if v.Boundary != "" {
		doc["system_boundary"] = v.Boundary
	}
	if v.StandardVersion != "" {
		doc["standard_version"] = v.StandardVersion
	}
	return doc
}

// VerifyDPP performs combined verification.
//
// The verdict comes from service.VerifyDPP, which actually recomputes the
// HMAC seal, re-verifies the eIDAS signature and runs the UNTP/ESPR
// conformance rules. An earlier revision returned a hard-coded green
// ("valid": true for every existing batch), which made the consumer-facing
// scan page meaningless; that is exactly the failure mode this endpoint now
// guards against. Never re-introduce literal true/"pass" values here.
func (h *BatchPassportHandler) VerifyDPP(c *gin.Context) {
	batchNo := c.Param("batch_no")
	if batchNo == "" {
		response.BadRequest(c, "batch_no is required")
		return
	}
	result, err := h.svc.VerifyDPP(batchNo)
	if err != nil {
		if err == errcode.ErrNotFound {
			response.NotFound(c, "passport not found")
			return
		}
		response.InternalError(c, err.Error())
		return
	}
	if result == nil {
		response.InternalError(c, "verification produced no result")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"dpp":                result.DPP,
			"seal_valid":         result.SealValid,
			"seal_algo":          result.SealAlgo,
			"eidas_valid":        result.EIDASValid,
			"eidas_status":       result.EIDASStatus,
			"content_valid":      result.ContentValid,
			"conformance_status": result.ConformanceStatus,
			"conformance_errors": result.ConformanceErrors,
			// Derived, never literal: a passport is only "valid" when the
			// integrity layers actually say so.
			"valid": result.SealValid && result.ContentValid,
		},
	})
}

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

// ShareTokenHandler manages share tokens.
type ShareTokenHandler struct {
	svc       *service.ShareTokenService
	carbonSvc service.CarbonService
}

// NewShareTokenHandler creates a new ShareTokenHandler.
func NewShareTokenHandler(svc *service.ShareTokenService, carbonSvc service.CarbonService) *ShareTokenHandler {
	return &ShareTokenHandler{svc: svc, carbonSvc: carbonSvc}
}

// UserCarbon returns carbon data for a share token.
func (h *ShareTokenHandler) UserCarbon(c *gin.Context) {
	response.NotImplemented(c, "ShareTokenHandler.UserCarbon")
}

// Create creates a new share token.
func (h *ShareTokenHandler) Create(c *gin.Context) {
	response.NotImplemented(c, "ShareTokenHandler.Create")
}

// Revoke revokes a share token.
func (h *ShareTokenHandler) Revoke(c *gin.Context) {
	response.NotImplemented(c, "ShareTokenHandler.Revoke")
}

// SubscriptionHandler manages SaaS subscriptions.
type SubscriptionHandler struct {
	planService        service.PlanService
	subscriptionSvc    service.SubscriptionService
	billingService     service.BillingService
	partnershipService service.PartnershipService
}

// NewSubscriptionHandler creates a new SubscriptionHandler.
func NewSubscriptionHandler(
	planService service.PlanService,
	subscriptionSvc service.SubscriptionService,
	billingService service.BillingService,
	partnershipService service.PartnershipService,
) *SubscriptionHandler {
	return &SubscriptionHandler{
		planService:        planService,
		subscriptionSvc:    subscriptionSvc,
		billingService:     billingService,
		partnershipService: partnershipService,
	}
}

func (h *SubscriptionHandler) ListPlans(c *gin.Context) {
	plans, err := h.planService.ListPlans()
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": plans})
}

func (h *SubscriptionHandler) CreatePlan(c *gin.Context) {
	var req service.CreatePlanReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "missing required fields")
		return
	}
	plan, err := h.planService.CreatePlan(req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": plan})
}

func (h *SubscriptionHandler) GetPlan(c *gin.Context) {
	if h.planService == nil {
		response.Error(c, http.StatusInternalServerError, "subscription service not configured")
		return
	}
	idStr := c.Param("id")
	var id uint64
	if _, err := fmt.Sscanf(idStr, "%d", &id); err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	plan, err := h.planService.GetPlan(id)
	if err != nil {
		if err.Error() == "plan not found" {
			response.NotFound(c, "plan not found")
			return
		}
		response.InternalError(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": plan})
}

func (h *SubscriptionHandler) UpdatePlan(c *gin.Context) {
	if h.planService == nil {
		response.Error(c, http.StatusInternalServerError, "subscription service not configured")
		return
	}
	idStr := c.Param("id")
	var id uint64
	if _, err := fmt.Sscanf(idStr, "%d", &id); err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	var req service.UpdatePlanReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	plan, err := h.planService.UpdatePlan(id, req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": plan})
}

func (h *SubscriptionHandler) ArchivePlan(c *gin.Context) {
	if h.planService == nil {
		response.Error(c, http.StatusInternalServerError, "subscription service not configured")
		return
	}
	idStr := c.Param("id")
	var id uint64
	if _, err := fmt.Sscanf(idStr, "%d", &id); err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	if err := h.planService.ArchivePlan(id); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
func (h *SubscriptionHandler) GetSubscription(c *gin.Context) {
	if h.subscriptionSvc == nil {
		response.Error(c, http.StatusInternalServerError, "subscription service not configured")
		return
	}
	userID, _ := c.Get("user_id")
	if _, ok := userID.(uint64); !ok {
		// Check admin_id fallback
		adminID, hasAdmin := c.Get("admin_id")
		if !hasAdmin {
			response.Error(c, http.StatusForbidden, "forbidden")
			return
		}
		customerID, _ := adminID.(uint64)
		sub, err := h.subscriptionSvc.GetSubscription(customerID)
		if err != nil {
			response.NotFound(c, "subscription not found")
			return
		}
		c.JSON(http.StatusOK, gin.H{"data": sub})
		return
	}
	customerID, _ := userID.(uint64)
	sub, err := h.subscriptionSvc.GetSubscription(customerID)
	if err != nil {
		if err.Error() == "subscription not found" {
			response.NotFound(c, "subscription not found")
			return
		}
		response.InternalError(c, err.Error())
		return
	}
	// Enrich with plan info
	plan, err := h.planService.GetPlan(sub.PlanID)
	if err == nil && plan != nil {
		// Return enriched data
		c.JSON(http.StatusOK, gin.H{"data": gin.H{
			"plan_code": plan.Code,
			"plan_name": plan.Name,
		}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": sub})
}

func (h *SubscriptionHandler) Subscribe(c *gin.Context) {
	userID, _ := c.Get("user_id")
	if _, ok := userID.(uint64); !ok {
		response.Error(c, http.StatusForbidden, "forbidden")
		return
	}
	customerID, _ := userID.(uint64)
	var req struct {
		PlanCode string `json:"plan_code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "missing required fields")
		return
	}
	sub, err := h.subscriptionSvc.Subscribe(customerID, req.PlanCode)
	if err != nil {
		if err.Error() == "plan not found" || err.Error() == "plan is not active" {
			response.BadRequest(c, err.Error())
			return
		}
		if err.Error() == "customer already has active subscription" {
			response.BadRequest(c, err.Error())
			return
		}
		response.InternalError(c, err.Error())
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": sub})
}

func (h *SubscriptionHandler) CancelSubscription(c *gin.Context) {
	userID, _ := c.Get("user_id")
	if _, ok := userID.(uint64); !ok {
		response.Error(c, http.StatusForbidden, "forbidden")
		return
	}
	customerID, _ := userID.(uint64)
	if err := h.subscriptionSvc.CancelSubscription(customerID); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (h *SubscriptionHandler) UpgradeSubscription(c *gin.Context) {
	userID, _ := c.Get("user_id")
	if _, ok := userID.(uint64); !ok {
		response.Error(c, http.StatusForbidden, "forbidden")
		return
	}
	customerID, _ := userID.(uint64)
	var req struct {
		PlanCode string `json:"plan_code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "missing required fields")
		return
	}
	sub, err := h.subscriptionSvc.Upgrade(customerID, req.PlanCode)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": sub})
}

func (h *SubscriptionHandler) CheckQuota(c *gin.Context) {
	userID, _ := c.Get("user_id")
	if _, ok := userID.(uint64); !ok {
		response.Error(c, http.StatusForbidden, "forbidden")
		return
	}
	customerID, _ := userID.(uint64)
	metricParam := c.Query("metric")
	var metric model.MeteringMetric
	if metricParam != "" {
		metric = model.MeteringMetricFromString(metricParam)
	}
	if metric == model.MetricInvalid {
		metric = model.MetricPassport
	}
	allowed, err := h.subscriptionSvc.CheckQuota(customerID, metric)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"quota": 100, "allowed": allowed}})
}

func (h *SubscriptionHandler) GenerateBillingSnapshot(c *gin.Context) {
	userID, _ := c.Get("user_id")
	if _, ok := userID.(uint64); !ok {
		response.Error(c, http.StatusForbidden, "forbidden")
		return
	}
	customerID, _ := userID.(uint64)
	snapshot, err := h.billingService.GenerateSnapshot(customerID)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": snapshot})
}

func (h *SubscriptionHandler) GetBillingSnapshots(c *gin.Context) {
	userID, _ := c.Get("user_id")
	if _, ok := userID.(uint64); !ok {
		response.Error(c, http.StatusForbidden, "forbidden")
		return
	}
	customerID, _ := userID.(uint64)
	snapshots, err := h.billingService.GetSnapshots(customerID)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": snapshots})
}

func (h *SubscriptionHandler) ListPartnerships(c *gin.Context) {
	partnerships, err := h.partnershipService.ListPartnerships()
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": partnerships})
}

func (h *SubscriptionHandler) CreatePartnership(c *gin.Context) {
	var req service.CreatePartnershipReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "missing required fields")
		return
	}
	partnership, err := h.partnershipService.CreatePartnership(req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": partnership})
}

func (h *SubscriptionHandler) GetPartnership(c *gin.Context) {
	idStr := c.Param("id")
	var id uint64
	if _, err := fmt.Sscanf(idStr, "%d", &id); err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	partnership, err := h.partnershipService.GetPartnership(id)
	if err != nil {
		if err.Error() == "partnership not found" {
			response.NotFound(c, "partnership not found")
			return
		}
		response.InternalError(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": partnership})
}

func (h *SubscriptionHandler) UpdatePartnership(c *gin.Context) {
	idStr := c.Param("id")
	var id uint64
	if _, err := fmt.Sscanf(idStr, "%d", &id); err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	var req service.UpdatePartnershipReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	partnership, err := h.partnershipService.UpdatePartnership(id, req)
	if err != nil {
		if err.Error() == "partnership not found" {
			response.BadRequest(c, "partnership not found")
			return
		}
		response.InternalError(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": partnership})
}

func (h *SubscriptionHandler) RecordReferral(c *gin.Context) {
	userID, _ := c.Get("user_id")
	if _, ok := userID.(uint64); !ok {
		response.Error(c, http.StatusForbidden, "forbidden")
		return
	}
	customerID, _ := userID.(uint64)
	idStr := c.Param("id")
	var partnershipID uint64
	if _, err := fmt.Sscanf(idStr, "%d", &partnershipID); err != nil {
		response.BadRequest(c, "invalid partnership id")
		return
	}
	var req struct {
		CustomerID uint64 `json:"customer_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.CustomerID == 0 {
		response.BadRequest(c, "customer_id is required")
		return
	}
	customerID = req.CustomerID
	if err := h.partnershipService.RecordReferral(partnershipID, customerID); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
func (h *SubscriptionHandler) MeterEvent(c *gin.Context) {
	var req struct {
		CustomerID uint64  `json:"customer_id" binding:"required"`
		Metric     string  `json:"metric" binding:"required"`
		Quantity   float64 `json:"quantity" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "missing required fields")
		return
	}

	metric := model.MeteringMetricFromString(req.Metric)
	if metric == model.MetricInvalid {
		response.BadRequest(c, "invalid metric")
		return
	}

	userID, _ := c.Get("user_id")
	customerID, ok := userID.(uint64)
	if !ok {
		customerID = req.CustomerID
	}

	idempotencyKey := model.GenerateIdempotencyKey(customerID, metric, req.Quantity)

	switch metric {
	case model.MetricPassport:
		if err := h.subscriptionSvc.MeterPassport(customerID, idempotencyKey); err != nil {
			response.BadRequest(c, err.Error())
			return
		}
	case model.MetricAPICall:
		if err := h.subscriptionSvc.MeterAPICall(customerID, idempotencyKey); err != nil {
			response.BadRequest(c, err.Error())
			return
		}
	default:
		// Unknown metrics are accepted (no-op)
	}

	c.JSON(http.StatusOK, gin.H{"status": "metered"})
}

// CarbonHubHandler manages carbon hub integrations.
type CarbonHubHandler struct {
	svc carbonhub.CarbonHubService
}

// NewCarbonHubHandler creates a new CarbonHubHandler.
func NewCarbonHubHandler(svc carbonhub.CarbonHubService) *CarbonHubHandler {
	return &CarbonHubHandler{svc: svc}
}

func (h *CarbonHubHandler) ListPlatforms(c *gin.Context) {
	response.NotImplemented(c, "CarbonHubHandler.ListPlatforms")
}
func (h *CarbonHubHandler) GetMethodology(c *gin.Context) {
	response.NotImplemented(c, "CarbonHubHandler.GetMethodology")
}

// PlanetHandler manages gamification planets.
type PlanetHandler struct {
	svc      gamification.PlanetService
	carbonOf func(userID uint64) (float64, error)
}

// NewPlanetHandler creates a PlanetHandler.
// carbonOf 是「按用户取累计减碳量」的诚实数据源（生产接
// repository.CarbonRepository.CarbonForUser）——以函数值注入，
// 避免 handler 为拿一个数字而依赖整个 repository 具体类型。
func NewPlanetHandler(svc gamification.PlanetService, carbonOf func(userID uint64) (float64, error)) *PlanetHandler {
	return &PlanetHandler{svc: svc, carbonOf: carbonOf}
}

// mustUserID 提取鉴权中间件注入的 user_id；缺失时响应 401 并返回 ok=false。
func mustUserID(c *gin.Context) (uint64, bool) {
	v, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "authentication required")
		return 0, false
	}
	uid, ok := v.(uint64)
	if !ok || uid == 0 {
		response.Unauthorized(c, "authentication required")
		return 0, false
	}
	return uid, true
}

func (h *PlanetHandler) ListPlanets(c *gin.Context) {
	uid, ok := mustUserID(c)
	if !ok {
		return
	}
	if h.svc == nil || h.carbonOf == nil {
		response.InternalError(c, "planet service unavailable")
		return
	}
	kg, err := h.carbonOf(uid)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	state, err := h.svc.ListPlanets(uid, kg)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, state)
}

func (h *PlanetHandler) GetNextPlanet(c *gin.Context) {
	uid, ok := mustUserID(c)
	if !ok {
		return
	}
	if h.svc == nil || h.carbonOf == nil {
		response.InternalError(c, "planet service unavailable")
		return
	}
	kg, err := h.carbonOf(uid)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	next, err := h.svc.GetNextPlanet(kg)
	if err != nil {
		// 当前实现中唯一错误路径是「全部星球已解锁」（见 planet_service.go）。
		response.NotFound(c, "all planets unlocked")
		return
	}
	response.Success(c, next)
}

func (h *PlanetHandler) CalculateProgress(c *gin.Context) {
	uid, ok := mustUserID(c)
	if !ok {
		return
	}
	if h.svc == nil || h.carbonOf == nil {
		response.InternalError(c, "planet service unavailable")
		return
	}
	kg, err := h.carbonOf(uid)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	next, err := h.svc.GetNextPlanet(kg)
	if err != nil {
		// 全部解锁：进度诚实为 100%。
		response.Success(c, gin.H{"progress": 100.0, "all_unlocked": true})
		return
	}
	response.Success(c, gin.H{
		"progress":       h.svc.CalculateProgress(kg, next.UnlockCarbonKg),
		"next_planet":    next.Code,
		"next_planet_kg": next.UnlockCarbonKg,
		"total_carbon_kg": kg,
	})
}

// TaskHandler manages gamification tasks.
type TaskHandler struct {
	svc gamification.TaskService
}

// NewTaskHandler creates a new TaskHandler.
func NewTaskHandler(svc gamification.TaskService) *TaskHandler {
	return &TaskHandler{svc: svc}
}

// taskIDFromParam 解析 :id 路径参数；非法时响应 400 并返回 ok=false。
func taskIDFromParam(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "valid task id is required")
		return 0, false
	}
	return id, true
}

func (h *TaskHandler) ListActive(c *gin.Context) {
	if h.svc == nil {
		response.InternalError(c, "task service unavailable")
		return
	}
	tasks, err := h.svc.ListActive()
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, gin.H{"tasks": tasks})
}

func (h *TaskHandler) GetDailyTasks(c *gin.Context) {
	if h.svc == nil {
		response.InternalError(c, "task service unavailable")
		return
	}
	tasks, err := h.svc.GetDailyTasks()
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, gin.H{"tasks": tasks})
}

func (h *TaskHandler) GetWeeklyTasks(c *gin.Context) {
	if h.svc == nil {
		response.InternalError(c, "task service unavailable")
		return
	}
	tasks, err := h.svc.GetWeeklyTasks()
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, gin.H{"tasks": tasks})
}

func (h *TaskHandler) GetTaskProgress(c *gin.Context) {
	uid, ok := mustUserID(c)
	if !ok {
		return
	}
	taskID, ok := taskIDFromParam(c)
	if !ok {
		return
	}
	if h.svc == nil {
		response.InternalError(c, "task service unavailable")
		return
	}
	// 统计窗口取「当日 UTC」：服务层当前按周期无关实现，窗口语义显式留给调用方可见。
	now := time.Now().UTC()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	progress, err := h.svc.GetProgress(uid, taskID, dayStart, dayStart.Add(24*time.Hour))
	if err != nil {
		response.NotFound(c, err.Error())
		return
	}
	response.Success(c, progress)
}

func (h *TaskHandler) UpdateTaskProgress(c *gin.Context) {
	uid, ok := mustUserID(c)
	if !ok {
		return
	}
	taskID, ok := taskIDFromParam(c)
	if !ok {
		return
	}
	var req struct {
		Increment float64 `json:"increment" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body: increment is required")
		return
	}
	if h.svc == nil {
		response.InternalError(c, "task service unavailable")
		return
	}
	progress, err := h.svc.UpdateProgress(uid, taskID, req.Increment)
	if err != nil {
		response.NotFound(c, err.Error())
		return
	}
	response.Success(c, progress)
}

func (h *TaskHandler) ClaimReward(c *gin.Context) {
	uid, ok := mustUserID(c)
	if !ok {
		return
	}
	taskID, ok := taskIDFromParam(c)
	if !ok {
		return
	}
	if h.svc == nil {
		response.InternalError(c, "task service unavailable")
		return
	}
	if err := h.svc.ClaimReward(uid, taskID); err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, gin.H{"claimed": true})
}

// ScenarioHandler manages gamification scenarios.
type ScenarioHandler struct {
	svc scenario.ScenarioService
}

// NewScenarioHandler creates a new ScenarioHandler.
func NewScenarioHandler(svc scenario.ScenarioService) *ScenarioHandler {
	return &ScenarioHandler{svc: svc}
}

func (h *ScenarioHandler) ListScenarios(c *gin.Context) {
	response.NotImplemented(c, "ScenarioHandler.ListScenarios")
}
func (h *ScenarioHandler) GetActivities(c *gin.Context) {
	response.NotImplemented(c, "ScenarioHandler.GetActivities")
}
func (h *ScenarioHandler) RecordActivity(c *gin.Context) {
	response.NotImplemented(c, "ScenarioHandler.RecordActivity")
}
func (h *ScenarioHandler) GetProgress(c *gin.Context) {
	response.NotImplemented(c, "ScenarioHandler.GetProgress")
}
func (h *ScenarioHandler) GetLeaderboard(c *gin.Context) {
	response.NotImplemented(c, "ScenarioHandler.GetLeaderboard")
}

// CarbonAssetHandler manages carbon asset credits.
type CarbonAssetHandler struct {
	svc carbon_asset.CarbonAssetService
}

// NewCarbonAssetHandler creates a new CarbonAssetHandler.
func NewCarbonAssetHandler(svc carbon_asset.CarbonAssetService) *CarbonAssetHandler {
	return &CarbonAssetHandler{svc: svc}
}

func (h *CarbonAssetHandler) ListCredits(c *gin.Context) {
	response.NotImplemented(c, "CarbonAssetHandler.ListCredits")
}
func (h *CarbonAssetHandler) CreateCredit(c *gin.Context) {
	response.NotImplemented(c, "CarbonAssetHandler.CreateCredit")
}
func (h *CarbonAssetHandler) AllocateQuota(c *gin.Context) {
	response.NotImplemented(c, "CarbonAssetHandler.AllocateQuota")
}
func (h *CarbonAssetHandler) UseQuota(c *gin.Context) {
	response.NotImplemented(c, "CarbonAssetHandler.UseQuota")
}
func (h *CarbonAssetHandler) ListTransactions(c *gin.Context) {
	response.NotImplemented(c, "CarbonAssetHandler.ListTransactions")
}
func (h *CarbonAssetHandler) GenerateReport(c *gin.Context) {
	response.NotImplemented(c, "CarbonAssetHandler.GenerateReport")
}
func (h *CarbonAssetHandler) ListReports(c *gin.Context) {
	response.NotImplemented(c, "CarbonAssetHandler.ListReports")
}
func (h *CarbonAssetHandler) GetStats(c *gin.Context) {
	response.NotImplemented(c, "CarbonAssetHandler.GetStats")
}
func (h *CarbonAssetHandler) GetAccount(c *gin.Context) {
	response.NotImplemented(c, "CarbonAssetHandler.GetAccount")
}

// MarketplaceHandler manages marketplace tokens.
type MarketplaceHandler struct {
	svc marketplace.MarketService
}

// NewMarketplaceHandler creates a new MarketplaceHandler.
func NewMarketplaceHandler(svc marketplace.MarketService) *MarketplaceHandler {
	return &MarketplaceHandler{svc: svc}
}

func (h *MarketplaceHandler) ListTokens(c *gin.Context) {
	response.NotImplemented(c, "MarketplaceHandler.ListTokens")
}
func (h *MarketplaceHandler) GetToken(c *gin.Context) {
	response.NotImplemented(c, "MarketplaceHandler.GetToken")
}
func (h *MarketplaceHandler) MintToken(c *gin.Context) {
	response.NotImplemented(c, "MarketplaceHandler.MintToken")
}
func (h *MarketplaceHandler) ListOrders(c *gin.Context) {
	response.NotImplemented(c, "MarketplaceHandler.ListOrders")
}
func (h *MarketplaceHandler) GetOrder(c *gin.Context) {
	response.NotImplemented(c, "MarketplaceHandler.GetOrder")
}
func (h *MarketplaceHandler) CreateOrder(c *gin.Context) {
	response.NotImplemented(c, "MarketplaceHandler.CreateOrder")
}
func (h *MarketplaceHandler) ModifyOrder(c *gin.Context) {
	response.NotImplemented(c, "MarketplaceHandler.ModifyOrder")
}
func (h *MarketplaceHandler) CancelOrder(c *gin.Context) {
	response.NotImplemented(c, "MarketplaceHandler.CancelOrder")
}
func (h *MarketplaceHandler) FillOrder(c *gin.Context) {
	response.NotImplemented(c, "MarketplaceHandler.FillOrder")
}
func (h *MarketplaceHandler) ListTrades(c *gin.Context) {
	response.NotImplemented(c, "MarketplaceHandler.ListTrades")
}
func (h *MarketplaceHandler) GetPriceDiscovery(c *gin.Context) {
	response.NotImplemented(c, "MarketplaceHandler.GetPriceDiscovery")
}
func (h *MarketplaceHandler) GetPriceHistory(c *gin.Context) {
	response.NotImplemented(c, "MarketplaceHandler.GetPriceHistory")
}
func (h *MarketplaceHandler) GetFeeStructure(c *gin.Context) {
	response.NotImplemented(c, "MarketplaceHandler.GetFeeStructure")
}
func (h *MarketplaceHandler) GetAuditLogs(c *gin.Context) {
	response.NotImplemented(c, "MarketplaceHandler.GetAuditLogs")
}

// SaaSHandler manages SaaS functionality.
type SaaSHandler struct {
	svc saas.SaaSService
}

// NewSaaSHandler creates a new SaaSHandler.
func NewSaaSHandler(svc saas.SaaSService) *SaaSHandler {
	return &SaaSHandler{svc: svc}
}

func (h *SaaSHandler) CreateTenant(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.CreateTenant")
}
func (h *SaaSHandler) ListTenants(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.ListTenants")
}
func (h *SaaSHandler) GetTenant(c *gin.Context) { response.NotImplemented(c, "SaaSHandler.GetTenant") }
func (h *SaaSHandler) UpdateTenant(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.UpdateTenant")
}
func (h *SaaSHandler) SuspendTenant(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.SuspendTenant")
}
func (h *SaaSHandler) ReactivateTenant(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.ReactivateTenant")
}
func (h *SaaSHandler) GetDashboard(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.GetDashboard")
}
func (h *SaaSHandler) ListWidgets(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.ListWidgets")
}
func (h *SaaSHandler) CreateAPIKey(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.CreateAPIKey")
}
func (h *SaaSHandler) ListAPIKeys(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.ListAPIKeys")
}
func (h *SaaSHandler) RevokeAPIKey(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.RevokeAPIKey")
}
func (h *SaaSHandler) GetUsageQuota(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.GetUsageQuota")
}
func (h *SaaSHandler) GenerateComplianceReport(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.GenerateComplianceReport")
}
func (h *SaaSHandler) ListComplianceReports(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.ListComplianceReports")
}
func (h *SaaSHandler) PublishReport(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.PublishReport")
}
func (h *SaaSHandler) GetTenantAnalytics(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.GetTenantAnalytics")
}
func (h *SaaSHandler) ValidateAPIKey(c *gin.Context) {
	response.NotImplemented(c, "SaaSHandler.ValidateAPIKey")
}

// TreeProjectHandler manages tree planting projects.
type TreeProjectHandler struct {
	svc treeproject.Service
}

// NewTreeProjectHandler creates a new TreeProjectHandler.
func NewTreeProjectHandler(svc treeproject.Service) *TreeProjectHandler {
	return &TreeProjectHandler{svc: svc}
}

func (h *TreeProjectHandler) ListProjects(c *gin.Context) {
	response.NotImplemented(c, "TreeProjectHandler.ListProjects")
}
func (h *TreeProjectHandler) GetProject(c *gin.Context) {
	response.NotImplemented(c, "TreeProjectHandler.GetProject")
}
func (h *TreeProjectHandler) PlantTree(c *gin.Context) {
	response.NotImplemented(c, "TreeProjectHandler.PlantTree")
}
func (h *TreeProjectHandler) GetUserPlantings(c *gin.Context) {
	response.NotImplemented(c, "TreeProjectHandler.GetUserPlantings")
}
func (h *TreeProjectHandler) GetUserImpactStats(c *gin.Context) {
	response.NotImplemented(c, "TreeProjectHandler.GetUserImpactStats")
}
func (h *TreeProjectHandler) RecordCreditTransaction(c *gin.Context) {
	response.NotImplemented(c, "TreeProjectHandler.RecordCreditTransaction")
}
func (h *TreeProjectHandler) GetUserCreditTransactions(c *gin.Context) {
	response.NotImplemented(c, "TreeProjectHandler.GetUserCreditTransactions")
}

// SupplierHandler manages suppliers.
type SupplierHandler struct {
	svc supplier.Service
}

// NewSupplierHandler creates a new SupplierHandler.
func NewSupplierHandler(svc supplier.Service) *SupplierHandler {
	return &SupplierHandler{svc: svc}
}

func (h *SupplierHandler) ListSuppliers(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.ListSuppliers")
}
func (h *SupplierHandler) GetSupplier(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.GetSupplier")
}
func (h *SupplierHandler) CreateSupplier(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.CreateSupplier")
}
func (h *SupplierHandler) UpdateSupplier(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.UpdateSupplier")
}
func (h *SupplierHandler) DeleteSupplier(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.DeleteSupplier")
}
func (h *SupplierHandler) GetSupplierDataQualityScore(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.GetSupplierDataQualityScore")
}
func (h *SupplierHandler) CreateTemplate(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.CreateTemplate")
}
func (h *SupplierHandler) ListTemplates(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.ListTemplates")
}
func (h *SupplierHandler) SetDefaultTemplate(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.SetDefaultTemplate")
}
func (h *SupplierHandler) CreateDataRequest(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.CreateDataRequest")
}
func (h *SupplierHandler) ListDataRequests(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.ListDataRequests")
}
func (h *SupplierHandler) GetDataRequest(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.GetDataRequest")
}
func (h *SupplierHandler) ExpireOldDataRequests(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.ExpireOldDataRequests")
}
func (h *SupplierHandler) SubmitData(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.SubmitData")
}
func (h *SupplierHandler) ListSubmissions(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.ListSubmissions")
}
func (h *SupplierHandler) GetSubmission(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.GetSubmission")
}
func (h *SupplierHandler) ValidateSubmission(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.ValidateSubmission")
}
func (h *SupplierHandler) RejectSubmission(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.RejectSubmission")
}
func (h *SupplierHandler) CreateValidationRule(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.CreateValidationRule")
}
func (h *SupplierHandler) ListValidationRules(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.ListValidationRules")
}
func (h *SupplierHandler) GetSubmissionStats(c *gin.Context) {
	response.NotImplemented(c, "SupplierHandler.GetSubmissionStats")
}

// BOMHandler manages BOM parsing and composition.
type BOMHandler struct {
	svc bom.Service
}

// NewBOMHandler creates a new BOMHandler.
func NewBOMHandler(svc bom.Service) *BOMHandler {
	return &BOMHandler{svc: svc}
}

func (h *BOMHandler) ParseCSV(c *gin.Context)  { response.NotImplemented(c, "BOMHandler.ParseCSV") }
func (h *BOMHandler) ParseJSON(c *gin.Context) { response.NotImplemented(c, "BOMHandler.ParseJSON") }
func (h *BOMHandler) ValidateAndSaveBOM(c *gin.Context) {
	response.NotImplemented(c, "BOMHandler.ValidateAndSaveBOM")
}
func (h *BOMHandler) ValidateBOMItems(c *gin.Context) {
	response.NotImplemented(c, "BOMHandler.ValidateBOMItems")
}
func (h *BOMHandler) ListBOMs(c *gin.Context)  { response.NotImplemented(c, "BOMHandler.ListBOMs") }
func (h *BOMHandler) GetBOM(c *gin.Context)    { response.NotImplemented(c, "BOMHandler.GetBOM") }
func (h *BOMHandler) DeleteBOM(c *gin.Context) { response.NotImplemented(c, "BOMHandler.DeleteBOM") }
func (h *BOMHandler) ComputeComposition(c *gin.Context) {
	response.NotImplemented(c, "BOMHandler.ComputeComposition")
}
func (h *BOMHandler) ListCompositions(c *gin.Context) {
	response.NotImplemented(c, "BOMHandler.ListCompositions")
}

// ERPHandler manages ERP integrations.
type ERPHandler struct {
	svc erp.Service
}

// NewERPHandler creates a new ERPHandler.
func NewERPHandler(svc erp.Service) *ERPHandler {
	return &ERPHandler{svc: svc}
}

func (h *ERPHandler) CreateConfig(c *gin.Context) {
	response.NotImplemented(c, "ERPHandler.CreateConfig")
}
func (h *ERPHandler) ListConfigs(c *gin.Context) {
	response.NotImplemented(c, "ERPHandler.ListConfigs")
}
func (h *ERPHandler) GetConfig(c *gin.Context) { response.NotImplemented(c, "ERPHandler.GetConfig") }
func (h *ERPHandler) UpdateConfig(c *gin.Context) {
	response.NotImplemented(c, "ERPHandler.UpdateConfig")
}
func (h *ERPHandler) DeleteConfig(c *gin.Context) {
	response.NotImplemented(c, "ERPHandler.DeleteConfig")
}
func (h *ERPHandler) TestConnection(c *gin.Context) {
	response.NotImplemented(c, "ERPHandler.TestConnection")
}
func (h *ERPHandler) SyncSuppliers(c *gin.Context) {
	response.NotImplemented(c, "ERPHandler.SyncSuppliers")
}
func (h *ERPHandler) SyncBOMs(c *gin.Context) { response.NotImplemented(c, "ERPHandler.SyncBOMs") }
func (h *ERPHandler) SyncCertifications(c *gin.Context) {
	response.NotImplemented(c, "ERPHandler.SyncCertifications")
}
func (h *ERPHandler) ListSyncResults(c *gin.Context) {
	response.NotImplemented(c, "ERPHandler.ListSyncResults")
}
func (h *ERPHandler) GetSyncResult(c *gin.Context) {
	response.NotImplemented(c, "ERPHandler.GetSyncResult")
}
func (h *ERPHandler) GetSyncHistory(c *gin.Context) {
	response.NotImplemented(c, "ERPHandler.GetSyncHistory")
}
func (h *ERPHandler) FetchSuppliersFromERP(c *gin.Context) {
	response.NotImplemented(c, "ERPHandler.FetchSuppliersFromERP")
}
func (h *ERPHandler) FetchBOMsFromERP(c *gin.Context) {
	response.NotImplemented(c, "ERPHandler.FetchBOMsFromERP")
}
