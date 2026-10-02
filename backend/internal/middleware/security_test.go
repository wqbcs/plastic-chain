package middleware

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// newSecurityEngine builds a minimal gin engine with the SecurityHeaders
// middleware applied, so we can assert on the emitted response headers.
func newSecurityEngine() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(SecurityHeaders())
	r.GET("/ping", func(c *gin.Context) { c.String(http.StatusOK, "pong") })
	return r
}

func TestSecurityHeadersSetsRequiredHeaders(t *testing.T) {
	r := newSecurityEngine()
	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	hdr := w.Result().Header
	if got := hdr.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want %q", got, "nosniff")
	}
	if got := hdr.Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("X-Frame-Options = %q, want %q", got, "DENY")
	}
	if got := hdr.Get("Referrer-Policy"); got != "no-referrer" {
		t.Errorf("Referrer-Policy = %q, want %q", got, "no-referrer")
	}
	if got := hdr.Get("Permissions-Policy"); got == "" {
		t.Errorf("Permissions-Policy header missing")
	}
	if got := hdr.Get("Content-Security-Policy"); got == "" {
		t.Errorf("Content-Security-Policy header missing")
	}
}

func TestSecurityHeadersCSPContainsKeyDirectives(t *testing.T) {
	r := newSecurityEngine()
	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	csp := w.Result().Header.Get("Content-Security-Policy")
	required := []string{
		"default-src 'self'",
		"script-src 'self'",
		"style-src 'self' 'unsafe-inline'",
		"img-src 'self' data: https:",
		"object-src 'none'",
		"base-uri 'self'",
		"frame-ancestors 'none'",
		"form-action 'self'",
		"report-uri /api/v1/csp-report",
	}
	for _, want := range required {
		if !bytes.Contains([]byte(csp), []byte(want)) {
			t.Errorf("CSP missing directive %q\nfull CSP: %s", want, csp)
		}
	}
}

func TestCSPReportHandlerAcceptsValidReport(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/csp-report", CSPReportHandler())
	// also register under the real path prefix used in app.go
	r.POST("/api/v1/csp-report", CSPReportHandler())

	report := map[string]any{
		"csp-report": map[string]any{
			"blocked-uri":        "https://evil.example.com",
			"violated-directive": "script-src 'self'",
		},
	}
	body, _ := json.Marshal(report)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/csp-report", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/csp-report")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNoContent {
		t.Errorf("status = %d, want %d", w.Code, http.StatusNoContent)
	}
}

func TestCSPReportHandlerHandlesMalformedBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/api/v1/csp-report", CSPReportHandler())

	req := httptest.NewRequest(http.MethodPost, "/api/v1/csp-report", bytes.NewReader([]byte("not-json{")))
	req.Header.Set("Content-Type", "application/csp-report")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNoContent {
		t.Errorf("status = %d, want %d", w.Code, http.StatusNoContent)
	}
}

func TestCSPReportHandlerHandlesEmptyBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/api/v1/csp-report", CSPReportHandler())

	req := httptest.NewRequest(http.MethodPost, "/api/v1/csp-report", bytes.NewReader(nil))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNoContent {
		t.Errorf("status = %d, want %d", w.Code, http.StatusNoContent)
	}
}
