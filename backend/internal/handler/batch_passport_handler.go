package handler

// BatchPassportHandler 批次护照（DPP）相关端点。
// 本文件由 stub_handlers.go 按域拆分而来（ADR-025 遗留事项 3，纯机械移动，零行为变化）。
import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/dppsig"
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
	// signer 是可空的对外签名密钥环（ADR-032）。nil = 本部署未启用对外签名，
	// 此时响应里不出现 signatures 字段 —— 前端据此如实退化成「仅平台可验」。
	signer *dppsig.KeyRing
}

// NewBatchPassportHandler creates a new BatchPassportHandler.
func NewBatchPassportHandler(svc service.BatchPassportService, eidasMgr *eidas.Manager) *BatchPassportHandler {
	return &BatchPassportHandler{svc: svc, eidasMgr: eidasMgr}
}

// WithDPPSigner 挂上对外签名密钥环（ADR-032）。
//
// 用链式 setter 而不是改构造函数签名：构造函数已有多个调用点（含契约测试），
// 签名能力是**可选**能力，不该逼所有调用方都知道它的存在。
func (h *BatchPassportHandler) WithDPPSigner(ring *dppsig.KeyRing) *BatchPassportHandler {
	h.signer = ring
	return h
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

	// ADR-032：对**这一份即将返回的 payload** 签名。
	//
	// 为什么签在 localize / redact 之后、而不是签数据库里的原始字段：
	// 第三方拿到响应后是拿这份 JSON 逐字节重算的。若我们签的是另一份字段集合
	// （比如本地化之前的中文原值），第三方在英文页面上永远验不过 ——
	// 那纸承诺就只在中文语境里成立，等于没成立。
	payload := gin.H{"dpp": v}
	if sigs := h.signPassport(v); len(sigs) > 0 {
		payload["signatures"] = sigs
	}
	c.JSON(http.StatusOK, gin.H{"code": 0, "data": payload})
}

// signPassport 为一份护照生成对外签名条目。未启用签名时返回 nil（响应里不出现该字段）。
//
// 失败时**不**让整份护照 500：护照本身是有效数据，签名是一次附加承诺。
// 这里绝不静默吞掉——写日志，让运维知道「这台机器在对外页面上看起来不可离线验证」
// 的原因是签名失败，而不是没配密钥。
func (h *BatchPassportHandler) signPassport(v *service.BatchPassportView) []dppsig.Signature {
	if h.signer == nil || !h.signer.Enabled() {
		return nil
	}
	// 与线上响应逐字一致：先按 JSON 编码再解码回 map。
	// 直接手搓 map 会漏掉 omitempty 与指针字段（certified）的真实输出形状，
	// 第三方重算时就会差一个字段。
	raw, err := json.Marshal(v)
	if err != nil {
		log.Printf("warning: DPP sign skipped (marshal failed): %v", err)
		return nil
	}
	view, err := dppsig.DecodeView(raw)
	if err != nil {
		log.Printf("warning: DPP sign skipped (decode failed): %v", err)
		return nil
	}
	// signed_at 取「护照内容最后一次定稿的时间」，而不是 now()：
	// 同一份护照每次请求都该得到同一份签名，否则第三方缓存、比对、留证都会失效。
	signedAt := v.UpdatedAt
	if signedAt == "" {
		signedAt = v.CreatedAt
	}
	if signedAt == "" {
		log.Printf("warning: DPP sign skipped (passport %s has neither updated_at nor created_at)", v.BatchNo)
		return nil
	}
	sig, err := h.signer.Sign(view, signedAt)
	if err != nil {
		log.Printf("warning: DPP sign skipped (sign failed): %v", err)
		return nil
	}
	return []dppsig.Signature{sig}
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
