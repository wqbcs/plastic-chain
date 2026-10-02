package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/middleware"
	"github.com/plastic-chain/backend/pkg/errcode"
)

// fakeAuthService is a hand-rolled stub of service.AuthService that records
// which revocation path the handler took.
type fakeAuthService struct {
	logoutCalledWith        string
	logoutByRefreshCalledOn string
	logoutErr               error
	logoutByRefreshErr      error
}

func (f *fakeAuthService) WechatLogin(code string) (string, string, error) {
	return "a", "r", nil
}

func (f *fakeAuthService) RefreshToken(refresh string) (string, string, error) {
	return "a", "r", nil
}

func (f *fakeAuthService) Logout(access string) error {
	f.logoutCalledWith = access
	return f.logoutErr
}

func (f *fakeAuthService) LogoutByRefresh(refresh string) error {
	f.logoutByRefreshCalledOn = refresh
	return f.logoutByRefreshErr
}

func (f *fakeAuthService) AdminLogin(username, password string) (string, string, error) {
	return "a", "r", nil
}

// newLogoutRequest builds a POST /auth/logout context with optional cookie and
// Authorization header, runs the handler, and returns the recorder.
func newLogoutRequest(t *testing.T, svc *fakeAuthService, cookie, bearer string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	if cookie != "" {
		c.Request.AddCookie(&http.Cookie{Name: middleware.RefreshCookieName, Value: cookie})
	}
	if bearer != "" {
		c.Request.Header.Set("Authorization", "Bearer "+bearer)
	}

	h := &AuthHandler{authService: svc}
	h.Logout(c)
	return w
}

// clearedCookieHeader returns the Set-Cookie line that expires the refresh
// cookie, or "" when the handler did not emit one.
func clearedCookieHeader(w *httptest.ResponseRecorder) string {
	for _, sc := range w.Header().Values("Set-Cookie") {
		if strings.HasPrefix(sc, middleware.RefreshCookieName+"=") && strings.Contains(sc, "Max-Age=0") {
			return sc
		}
	}
	return ""
}

// The regression this whole change exists for: an expired access token must
// NOT prevent the refresh cookie from being dropped. Otherwise "sign out" is a
// no-op on a shared machine — the next page load silently re-authenticates via
// the still-valid 7-day cookie.
func TestLogoutClearsCookieEvenWithoutAuthorizationHeader(t *testing.T) {
	svc := &fakeAuthService{}
	w := newLogoutRequest(t, svc, "cookie-refresh-token", "")

	if w.Code != http.StatusOK {
		t.Fatalf("logout must be idempotent, got status %d", w.Code)
	}
	if clearedCookieHeader(w) == "" {
		t.Fatalf("refresh cookie was not cleared; Set-Cookie=%v", w.Header().Values("Set-Cookie"))
	}
	if svc.logoutByRefreshCalledOn != "cookie-refresh-token" {
		t.Fatalf("expected revoke via refresh cookie, got %q", svc.logoutByRefreshCalledOn)
	}
}

// With no credentials at all the endpoint must still succeed and still clear
// the cookie — repeat logouts and stale tabs must not produce errors.
func TestLogoutWithNoCredentialsIsIdempotent(t *testing.T) {
	svc := &fakeAuthService{}
	w := newLogoutRequest(t, svc, "", "")

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for credential-less logout, got %d", w.Code)
	}
	if clearedCookieHeader(w) == "" {
		t.Fatal("refresh cookie was not cleared")
	}
	if svc.logoutByRefreshCalledOn != "" || svc.logoutCalledWith != "" {
		t.Fatal("no revocation should be attempted without credentials")
	}
}

// Non-browser clients (no cookie jar) must still be able to end their session
// using the access token.
func TestLogoutFallsBackToAccessTokenWhenCookieMissing(t *testing.T) {
	svc := &fakeAuthService{}
	w := newLogoutRequest(t, svc, "", "access-token-value")

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if svc.logoutCalledWith != "access-token-value" {
		t.Fatalf("expected access-token fallback, got %q", svc.logoutCalledWith)
	}
}

// If the cookie holds a token the service rejects, the access token is tried
// next rather than giving up.
func TestLogoutFallsBackWhenRefreshRevocationFails(t *testing.T) {
	svc := &fakeAuthService{logoutByRefreshErr: errcode.ErrTokenInvalid}
	w := newLogoutRequest(t, svc, "stale-cookie", "access-token-value")

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if svc.logoutByRefreshCalledOn != "stale-cookie" {
		t.Fatal("refresh revocation should have been attempted first")
	}
	if svc.logoutCalledWith != "access-token-value" {
		t.Fatal("expected fallback to the access token after refresh revocation failed")
	}
	if clearedCookieHeader(w) == "" {
		t.Fatal("cookie must be cleared regardless of revocation outcome")
	}
}

// A malformed Authorization header must not be mistaken for a bearer token.
func TestLogoutIgnoresMalformedAuthorizationHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &fakeAuthService{}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	c.Request.Header.Set("Authorization", "Basic dXNlcjpwYXNz")

	h := &AuthHandler{authService: svc}
	h.Logout(c)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if svc.logoutCalledWith != "" {
		t.Fatalf("non-bearer scheme must not be forwarded as a token, got %q", svc.logoutCalledWith)
	}
}
