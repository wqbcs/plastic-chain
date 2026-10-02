package middleware

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSetRefreshCookieAttributes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)

	SetRefreshCookie(c, "rt-secret")

	sc := w.Header().Get("Set-Cookie")
	if sc == "" {
		t.Fatalf("Set-Cookie header missing")
	}
	if !contains(sc, "pc_rt=rt-secret") {
		t.Errorf("cookie value not set, got %q", sc)
	}
	if !contains(sc, "HttpOnly") {
		t.Errorf("HttpOnly missing, got %q", sc)
	}
	if !contains(sc, "SameSite=Lax") {
		t.Errorf("SameSite=Lax missing, got %q", sc)
	}
	if contains(sc, "Secure") {
		t.Errorf("Secure must NOT be set without TLS, got %q", sc)
	}
	if !contains(sc, "Path=/") {
		t.Errorf("Path=/ missing, got %q", sc)
	}
}

func TestSetRefreshCookieSecureOverTLS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodGet, "https://example.com/", nil)
	req.TLS = &tls.ConnectionState{}
	c.Request = req

	SetRefreshCookie(c, "rt")
	if !contains(w.Header().Get("Set-Cookie"), "Secure") {
		t.Errorf("Secure must be set over TLS")
	}
}

func TestRefreshTokenFromCookie(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: RefreshCookieName, Value: "rt-abc"})
	c.Request = req

	if got := RefreshTokenFromCookie(c); got != "rt-abc" {
		t.Errorf("RefreshTokenFromCookie = %q, want rt-abc", got)
	}

	// Absent cookie returns empty string.
	c2, _ := gin.CreateTestContext(httptest.NewRecorder())
	c2.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	if got := RefreshTokenFromCookie(c2); got != "" {
		t.Errorf("RefreshTokenFromCookie = %q, want empty", got)
	}
}

func TestClearRefreshCookie(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	ClearRefreshCookie(c)
	sc := w.Header().Get("Set-Cookie")
	if !contains(sc, "pc_rt=") {
		t.Errorf("clear cookie not set, got %q", sc)
	}
	// Go emits Max-Age=0 (with a past Expires) for a negative MaxAge, which
	// instructs the browser to delete the cookie immediately.
	if !contains(sc, "Max-Age=0") {
		t.Errorf("clear cookie should expire, got %q", sc)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
