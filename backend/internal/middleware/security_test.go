package middleware

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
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

// TestSanitizeForLogBlocksLogInjection 对抗性用例：CSP 上报端点匿名开放，
// 请求体完全由攻击者控制。若直接写日志，内嵌的 \n 可以伪造出额外的日志行
// （log forging），污染所有下游日志消费者。
func TestSanitizeForLogBlocksLogInjection(t *testing.T) {
	got := sanitizeForLog("line1\n[ERROR] forged critical line\r\nline2")
	if strings.ContainsAny(got, "\n\r") {
		t.Fatalf("P0：净化后仍含换行/回车，日志可被伪造: %q", got)
	}
	if !strings.Contains(got, "\\n") || !strings.Contains(got, "\\r") {
		t.Fatalf("P0：换行应被转义为可见占位符而非静默丢弃（丢字符会掩盖取证）: %q", got)
	}
}

func TestSanitizeForLogStripsControlChars(t *testing.T) {
	got := sanitizeForLog("before\x00\x07\x1b[31mafter\x7f")
	for _, r := range got {
		if r < 0x20 || r == 0x7f {
			t.Fatalf("P0：净化后仍含控制字符 %q（完整输出 %q）", r, got)
		}
	}
	if !strings.Contains(got, "[31m") {
		t.Fatalf("ANSI 转义序列未被降级，终端日志可被着色注入: %q", got)
	}
}

func TestSanitizeForLogTruncates(t *testing.T) {
	long := strings.Repeat("A", maxCSPLogLen+5000)
	got := sanitizeForLog(long)
	if len(got) > maxCSPLogLen+len("...(truncated)") {
		t.Fatalf("P0：超长输入未被截断，长度为 %d（上限 %d）", len(got), maxCSPLogLen)
	}
	if !strings.HasSuffix(got, "...(truncated)") {
		t.Fatalf("P0：截断后应有明确标记，否则取证时无法判断是否完整: %q", got[:40])
	}
}

// TestCSPReportHandlerLogsAreSingleLine 端到端验证：把带换行的上报体打进日志后，
// 输出必须仍是一行（用捕获 log 输出的方式断言）。
func TestCSPReportHandlerLogsAreSingleLine(t *testing.T) {
	gin.SetMode(gin.TestMode)

	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)

	r := gin.New()
	r.POST("/api/v1/csp-report", CSPReportHandler())
	body := `{"csp-report":{"violated":"script-src","payload":"evil\n[FATAL] injected"}}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/csp-report", strings.NewReader(body))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusNoContent)
	}
	out := buf.String()
	if strings.Count(out, "[csp-violation]") != 1 {
		t.Fatalf("P0：日志里出现了 %d 条 csp-violation 记录，说明换行伪造了额外日志行:\n%s",
			strings.Count(out, "[csp-violation]"), out)
	}
	if strings.Contains(out, "[FATAL] injected\n") {
		t.Fatalf("P0：伪造的日志行被原样写入: %s", out)
	}
}
