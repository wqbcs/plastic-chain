package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// countingReader reports how many bytes were actually pulled out of the
// request body, so the test can prove whether the middleware streams a bounded
// prefix or slurps the whole thing into memory.
type countingReader struct {
	remaining int64
	read      int64
}

func (r *countingReader) Read(p []byte) (int, error) {
	if r.remaining <= 0 {
		return 0, io.EOF
	}
	n := int64(len(p))
	if n > r.remaining {
		n = r.remaining
	}
	for i := int64(0); i < n; i++ {
		p[i] = 'A'
	}
	r.remaining -= n
	r.read += n
	return int(n), nil
}

func (r *countingReader) Close() error { return nil }

// TestRefreshRateKeyReadsUnboundedBody is a PROOF-OF-CONCEPT documenting that
// refreshRateKey (internal/app/app.go) calls io.ReadAll on an unauthenticated
// request body with no size ceiling.
//
// A legitimate payload here is a single JWT — roughly 300 bytes. The rate-limit
// key function runs BEFORE the limiter decides whether to spend a token, so an
// attacker pays no quota for making the server allocate.
//
// Once a ceiling is in place (http.MaxBytesReader or io.LimitReader), this test
// flips to asserting the ceiling holds.
func TestRefreshRateKeyReadsUnboundedBody(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const oversized = 8 << 20 // 8 MiB — ~28,000x a real refresh_token payload

	body := &countingReader{remaining: oversized}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	c.Request.Body = body

	key := refreshRateKey(c)

	t.Logf("refreshRateKey returned %q after reading %d bytes", key, body.read)

	if body.read >= oversized {
		t.Errorf("UNBOUNDED READ CONFIRMED: refreshRateKey pulled all %d bytes "+
			"(%d MiB) of an unauthenticated request body into memory before the "+
			"rate limiter spent a token. A real refresh_token payload is ~300 "+
			"bytes. Fix: wrap c.Request.Body in http.MaxBytesReader (or "+
			"io.LimitReader) with a ceiling of a few KiB before reading.",
			body.read, body.read>>20)
	}
}

// TestRefreshRateKeyPreservesBodyForHandler guards the contract the helper
// depends on: after the key function runs, the downstream handler must still be
// able to bind the JSON payload. This one should pass today and must keep
// passing after the size ceiling is added.
func TestRefreshRateKeyPreservesBodyForHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const payload = `{"refresh_token":"header.payload.signature"}`

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh",
		strings.NewReader(payload))

	_ = refreshRateKey(c)

	var bound struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := c.ShouldBindJSON(&bound); err != nil {
		t.Fatalf("body was not restored for the handler: %v", err)
	}
	if bound.RefreshToken != "header.payload.signature" {
		t.Fatalf("restored body corrupted: got %q", bound.RefreshToken)
	}
}
