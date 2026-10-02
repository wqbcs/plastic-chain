package middleware

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// SecurityHeaders applies defense-in-depth HTTP security headers to every
// response. It complements the SPA's own <meta> CSP (which cannot express
// frame-ancestors / report-uri) and blocks common XSS / clickjacking /
// data-exfiltration vectors even if a view layer accidentally renders untrusted
// HTML. This is the OWASP A03:2021 (XSS) hardening counterpart to the P0-4
// Split-Token work (OWASP A02:2021).
//
// CSP rationale (aligned with the frontend build-time <meta> CSP):
//   - default-src 'self'      : no third-party origins by default
//   - script-src 'self'       : only our own bundles; NOT 'unsafe-inline'/eval.
//     The Vue SPA uses external module scripts, so a
//     strict policy is viable without breaking the app.
//   - style-src 'self' 'unsafe-inline' : Vant/Vue inject runtime inline styles;
//     allowing inline styles is the accepted trade-off
//     (style injection is far lower risk than script).
//   - img-src 'self' data: https:   : allow base64 (data:) images + CDN
//   - font-src 'self' data:         : icon fonts
//   - connect-src 'self' wss: https: : API + websocket + external AI service
//   - object-src 'none'        : no Flash / plugins
//   - base-uri 'self'          : prevent <base> tag hijack
//   - frame-ancestors 'none'   : no clickjacking (meta CSP cannot set this)
//   - form-action 'self'       : no form submission to an external origin
//   - report-uri /api/v1/csp-report : violations logged server-side for observability
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("Content-Security-Policy", cspPolicy())
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		// HSTS only makes sense over TLS; emitting it on plain HTTP in dev would
		// be misleading and could confuse local tooling.
		if c.Request != nil && c.Request.TLS != nil {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		c.Next()
	}
}

// cspPolicy returns the canonical Content-Security-Policy string. Kept as a
// function so tests can assert on individual directives without duplicating
// the policy literal.
func cspPolicy() string {
	return strings.Join([]string{
		"default-src 'self'",
		"script-src 'self'",
		"style-src 'self' 'unsafe-inline'",
		"img-src 'self' data: https:",
		"font-src 'self' data:",
		"connect-src 'self' wss: https:",
		"object-src 'none'",
		"base-uri 'self'",
		"frame-ancestors 'none'",
		"form-action 'self'",
		"report-uri /api/v1/csp-report",
	}, "; ")
}

// CSPReportHandler receives CSP violation reports. Browsers POST them with
// Content-Type "application/csp-report" and a JSON body shaped either as
// {"csp-report": {...}} (the classic report-uri envelope) or the bare report
// object. The handler normalizes both shapes into a single log line and always
// responds 204 so the browser is never left hanging. It is fire-and-forget: a
// malformed or missing body must never break the request flow.
func CSPReportHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		body, err := io.ReadAll(io.LimitReader(c.Request.Body, 64*1024))
		if err != nil {
			c.Status(http.StatusNoContent)
			return
		}
		var raw map[string]any
		if jsonErr := json.Unmarshal(body, &raw); jsonErr == nil {
			if report, ok := raw["csp-report"].(map[string]any); ok {
				log.Printf("[csp-violation] %v", report)
			} else {
				log.Printf("[csp-violation] %s", string(body))
			}
		} else {
			log.Printf("[csp-violation] unparseable report: %s", string(body))
		}
		c.Status(http.StatusNoContent)
	}
}
