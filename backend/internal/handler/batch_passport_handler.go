package handler

// BatchPassportHandler 批次护照（DPP）相关端点。
// 本文件由 stub_handlers.go 按域拆分而来（ADR-025 遗留事项 3，纯机械移动，零行为变化）。
import (
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/eidas"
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

	// ADR-032：签名**从库里读**，不在读取时现算。
	//
	// 现算的致命处：改库之后下一次请求会自动得到一份与改后内容匹配的新签名，
	// 于是签名从「平台当时的承诺」退化成「平台此刻愿意签的话」——第三方越是
	// 认真验，被糊弄得越是彻底。落库之后，改库不会带来新签名，一验就露。
	//
	// 语言不影响签名：*_display 是展示层字段，已在 signableFields 里排除，
	// 中文页与英文页拿到的是同一份签名（同一份承诺）。
	//
	// 裁剪视图（?view=consumer/recycler）会清掉大量被签字段，那份 JSON 本来
	// 就没有对应签名。此时不挂签名，并如实说明去哪儿验。
	payload := gin.H{"dpp": v}
	if c.Query("view") == "" {
		sigs, sigErr := h.svc.DPPSignatures(batchNo)
		if sigErr != nil {
			// 落库签名损坏：不能当作「没签名」悄悄放过，那就是把损坏洗成清白。
			log.Printf("warning: DPP signatures unreadable for %s: %v", batchNo, sigErr)
		} else if len(sigs) > 0 {
			payload["signatures"] = sigs
		}
	} else {
		payload["signatures_omitted"] = "redacted view carries no signature; request the default view to verify offline"
	}
	c.JSON(http.StatusOK, gin.H{"code": 0, "data": payload})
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
	out := gin.H{
		"dpp":                result.DPP,
		"seal_valid":         result.SealValid,
		"seal_algo":          result.SealAlgo,
		"eidas_valid":        result.EIDASValid,
		"eidas_status":       result.EIDASStatus,
		"content_valid":      result.ContentValid,
		"conformance_status": result.ConformanceStatus,
		"conformance_errors": result.ConformanceErrors,
	}
	// 签名层必须出现在这个「联合验证」返回里。此前它只报 seal / eidas / content，
	// 第三方拿到 valid:true 会以为护照整体可信 —— 而对外签名压根没被验过。
	if result.Signature != nil {
		out["signature"] = result.Signature
		out["signature_state"] = result.Signature.State
		out["signature_kid"] = result.Signature.Kid
		out["signature_signed_at"] = result.Signature.SignedAt
	}
	// Derived, never literal: a passport is only "valid" when the integrity
	// layers actually say so. 签名验不过（内容与承诺对不上）也直接判无效；
	// absent / not_configured / unknown_kid 属于「没有可验的东西」或「验的条件不具备」，
	// 不静默算成有效，也不越权判成伪造——如实列出状态，由消费者决定信到什么程度。
	signatureBroken := result.Signature != nil && result.Signature.State == service.SigStateInvalid
	out["valid"] = result.SealValid && result.ContentValid && !signatureBroken
	c.JSON(http.StatusOK, gin.H{"data": out})
}
