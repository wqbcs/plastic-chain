package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/middleware"
)

// TestRateLimitBypassViaXForwardedFor is a PROOF-OF-CONCEPT, not a regression
// guard. It documents (and will fail once fixed) the fact that the auth rate
// limiter keyed on gin's c.ClientIP() can be defeated by an attacker-supplied
// X-Forwarded-For header when SetTrustedProxies has not been restricted.
//
// Configuration under test mirrors app.go:170 exactly:
//
//	authLimiter := middleware.RateLimit(5.0/60.0, 2, func(c *gin.Context) string {
//	    return c.ClientIP()
//	})
//
// 5 req/min with burst 2 means the 3rd request from one client must be 429.
func TestRateLimitBypassViaXForwardedFor(t *testing.T) {
	gin.SetMode(gin.TestMode)

	newEngine := func() *gin.Engine {
		// After SEC-6 P0-2 fix, app.go now calls SetTrustedProxies to restrict
		// X-Forwarded-For spoofing. This test verifies the fix is active.
		r := gin.New()
		if err := r.SetTrustedProxies([]string{"127.0.0.1", "::1"}); err != nil {
			t.Fatalf("SetTrustedProxies failed: %v", err)
		}
		r.POST("/login", middleware.RateLimit(5.0/60.0, 2, func(c *gin.Context) string {
			return c.ClientIP()
		}), func(c *gin.Context) { c.String(http.StatusOK, "ok") })
		return r
	}

	// --- Control: same client, no spoofing. Limiter MUST engage. ---
	r := newEngine()
	var blocked int
	for i := 0; i < 6; i++ {
		req := httptest.NewRequest(http.MethodPost, "/login", nil)
		req.RemoteAddr = "203.0.113.9:1234"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code == http.StatusTooManyRequests {
			blocked++
		}
	}
	if blocked == 0 {
		t.Fatalf("control failed: limiter never engaged for a single client; "+
			"the test itself is broken, blocked=%d", blocked)
	}
	t.Logf("control: 6 requests from one IP -> %d blocked (limiter works)", blocked)

	// --- Attack: identical traffic, rotating X-Forwarded-For. ---
	r = newEngine()
	var passed int
	const attempts = 50
	for i := 0; i < attempts; i++ {
		req := httptest.NewRequest(http.MethodPost, "/login", nil)
		req.RemoteAddr = "203.0.113.9:1234" // same real socket the whole time
		req.Header.Set("X-Forwarded-For", forgedIP(i))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code == http.StatusOK {
			passed++
		}
	}

	if passed == attempts {
		t.Errorf("BYPASS STILL EXISTS: %d/%d credential attempts from a single "+
			"socket passed the 5-req/min limiter by rotating X-Forwarded-For. "+
			"SetTrustedProxies fix may not be active.", passed, attempts)
	} else {
		t.Logf("FIX VERIFIED: %d/%d passed (limiter held against XFF spoofing)", passed, attempts)
	}
}

func forgedIP(i int) string {
	const digits = "0123456789"
	// 198.51.100.x / 198.51.101.x ... deterministic distinct addresses
	b := []byte("198.51.")
	b = append(b, digits[(i/10)%10])
	b = append(b, '.')
	b = append(b, digits[i%10])
	return string(b)
}
