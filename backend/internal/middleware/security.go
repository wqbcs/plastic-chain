package middleware

import (
	"encoding/json"
	"fmt"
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
//   - font-src 'self' data:         : icon fonts. IMPORTANT: Vant's icon CSS
//     declares a second src at at.alicdn.com; browsers that
//     fall through to it get blocked here and every van-icon
//     silently renders blank. The frontend therefore self-hosts
//     the font (src/assets/fonts/vant-icon.woff2) and
//     scripts/check_icon_font.mjs fails the build if the last
//     vant-icon @font-face is not a local woff2. Do not "fix"
//     missing icons by widening this directive.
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

// maxCSPLogLen caps how much of a violation report is ever written to the log.
// The endpoint is unauthenticated, so the body is fully attacker-controlled.
const maxCSPLogLen = 512

// sanitizeForLog makes attacker-controlled bytes safe to write to a single log
// line. Without this, a report body containing "\n" can forge additional log
// lines (log injection / log forging), which corrupts every downstream log
// consumer — from grep to a SIEM correlation rule.
func sanitizeForLog(s string) string {
	// 控制字符（含 \r \n \t）与 DEL 一律替换为可见占位符
	cleaned := make([]rune, 0, len(s))
	for _, r := range s {
		switch {
		case r == '\n':
			cleaned = append(cleaned, []rune("\\n")...)
		case r == '\r':
			cleaned = append(cleaned, []rune("\\r")...)
		case r == '\t':
			cleaned = append(cleaned, []rune("\\t")...)
		case r < 0x20 || r == 0x7f:
			cleaned = append(cleaned, '?')
		default:
			cleaned = append(cleaned, r)
		}
	}
	out := string(cleaned)
	if len(out) > maxCSPLogLen {
		out = out[:maxCSPLogLen] + "...(truncated)"
	}
	return out
}

// CSPReportHandler receives CSP violation reports. Browsers POST them with
// Content-Type "application/csp-report" and a JSON body shaped either as
// {"csp-report": {...}} (the classic report-uri envelope) or the bare report
// object. The handler normalizes both shapes into a single log line and always
// responds 204 so the browser is never left hanging. It is fire-and-forget: a
// malformed or missing body must never break the request flow.
//
// This endpoint is unauthenticated by protocol necessity (browsers send
// violation reports without credentials), so the body is entirely
// attacker-controlled. Two controls make that acceptable:
//  1. the body is sanitized and truncated before it ever reaches the log
//     (see sanitizeForLog) — otherwise a report can forge log lines;
//  2. the route must be rate-limited at registration (see app.go) — otherwise
//     an anonymous client can flood the log with 64 KB bodies.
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
				log.Printf("[csp-violation] %s", sanitizeForLog(fmt.Sprintf("%v", report)))
			} else {
				log.Printf("[csp-violation] %s", sanitizeForLog(string(body)))
			}
		} else {
			log.Printf("[csp-violation] unparseable report: %s", sanitizeForLog(string(body)))
		}
		c.Status(http.StatusNoContent)
	}
}
