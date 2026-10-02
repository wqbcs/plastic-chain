package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/pkg/jwt"
)

// RefreshCookieName is the name of the HttpOnly cookie that carries the
// long-lived refresh token. It is intentionally distinct from the access-token
// scheme: the access token lives only in memory on the SPA and is sent via the
// Authorization header, while the refresh token is never readable by JS.
const RefreshCookieName = "pc_rt"

// refreshCookie builds the refresh-token cookie with the attributes required by
// OWASP A02 (2021): HttpOnly (no JS access → XSS can't steal it), SameSite=Lax
// (CSRF mitigation for same-site SPAs), and Secure automatically enabled when
// the request arrived over TLS (we never emit Secure over plain HTTP in dev).
func refreshCookie(value string, maxAge int, c *gin.Context) *http.Cookie {
	secure := false
	if c.Request != nil && c.Request.TLS != nil {
		secure = true
	}
	return &http.Cookie{
		Name:     RefreshCookieName,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   maxAge,
	}
}

// SetRefreshCookie writes the refresh token as an HttpOnly cookie.
func SetRefreshCookie(c *gin.Context, token string) {
	http.SetCookie(c.Writer, refreshCookie(token, int(jwt.RefreshTokenTTL.Seconds()), c))
}

// ClearRefreshCookie expires the refresh cookie immediately.
func ClearRefreshCookie(c *gin.Context) {
	http.SetCookie(c.Writer, refreshCookie("", -1, c))
}

// RefreshTokenFromCookie returns the refresh token stored in the HttpOnly
// cookie, or an empty string if the cookie is absent.
func RefreshTokenFromCookie(c *gin.Context) string {
	cookie, err := c.Request.Cookie(RefreshCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}
