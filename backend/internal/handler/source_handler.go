package handler

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/domain/dpp"
	"github.com/plastic-chain/backend/internal/domain/share"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/plastic-chain/backend/pkg/response"
)

// defaultTraceBaseURL is the safety-net fallback used only when configuration
// leaves TraceBaseURL empty (e.g. the test bootstrap in app.go). The operator
// MUST set TRACE_BASE_URL so the QR resolves to the real public trace host.
const defaultTraceBaseURL = "https://trace.sulian.app"

// SourceHandler handles traceability HTTP endpoints
type SourceHandler struct {
	productRepo  *repository.ProductRepository
	sourceSvc    *service.SourceProductService
	traceBaseURL string
}

// NewSourceHandler builds a SourceHandler backed by a repository + the source
// aggregation service (R12 CO-3). traceBaseURL is the public host that the
// scannable QR points at (config-driven, never hardcoded in business logic).
func NewSourceHandler(productRepo *repository.ProductRepository, sourceSvc *service.SourceProductService, traceBaseURL string) *SourceHandler {
	return &SourceHandler{productRepo: productRepo, sourceSvc: sourceSvc, traceBaseURL: traceBaseURL}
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

// GeneratePoster builds the share payload for a product's traceability poster.
// It returns a REAL, scannable QR (base64 PNG data URL) encoding the product's
// public trace URL. The mini-program composites this onto a poster canvas via a
// client-side canvas component (e.g. Painter / wxml-to-canvas) — the
// platform-optimal split: server owns the verifiable QR, client owns visual
// composition. This is the 履历 share flywheel (PRD §4.2 / §5.1.4).
//
//	POST /api/v1/source/:code/share-poster
func (h *SourceHandler) GeneratePoster(c *gin.Context) {
	code := c.Param("code")
	if code == "" {
		response.BadRequest(c, "missing product code")
		return
	}

	// Issue a QR only for a product that actually exists.
	if _, err := h.sourceSvc.GetSourceProduct(code); err != nil {
		if errors.Is(err, errcode.ErrNotFound) {
			response.NotFound(c, "product not found")
			return
		}
		response.InternalError(c, "failed to load product")
		return
	}

	base := h.traceBaseURL
	if base == "" {
		base = defaultTraceBaseURL
	}
	traceURL := strings.TrimRight(base, "/") + "/trace/" + code

	// Encode the trace URL as a typed EN 18219 UPI (GS1 Digital Link scheme,
	// self-hosted resolver link). This makes the 履历 share code resolver-ready
	// — the same QR can later serve a regulator DPP link via the linkset, with
	// no second code. Self-issued identifiers are explicitly permitted by EN
	// 18219, so 塑链 mints its own UPI and stays registry-free (v3 plan §3 P2-1).
	upi, upiErr := dpp.NewUPI(dpp.SchemeGS1DigitalLink, traceURL, dpp.LevelItem)
	upiLinkset := ""
	if upiErr == nil {
		if ls, lsErr := upi.LinksetJSON(base); lsErr == nil {
			upiLinkset = ls
		}
	}

	qrDataURL, err := share.TraceQRDataURL(traceURL, 512)
	if err != nil {
		response.InternalError(c, "failed to generate QR")
		return
	}

	// Surface the verifiable material-truth block on the share poster too —
	// the same BOM the trace view renders. This keeps the 履历可分享 flywheel
	// defensible against greenwashing: a shared poster that claims recycled
	// content must also show the auditable composition behind it.
	response.Success(c, gin.H{
		"code":           code,
		"trace_url":      traceURL,
		"qr_data_url":    qrDataURL,
		"upi":            upi.Value,
		"upi_scheme":     string(upi.Scheme),
		"upi_strict":     upi.IsStrictGS1DigitalLink(),
		"upi_linkset":    upiLinkset,
		"material_truth": h.sourceSvc.GetMaterialForProduct(code),
	})
}
