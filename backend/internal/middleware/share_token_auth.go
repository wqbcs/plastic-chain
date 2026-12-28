package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/errcode"
)

// ShareTokenAuth validates share tokens for consumer-facing endpoints.
//
// 令牌可以从两处来，按优先级：
//  1. URL 路径参数 `:token` —— 扫码/点链接场景。用户拿到的就是一条链接，
//     浏览器导航不可能自动加 Authorization 头；只认 header 等于「分享出去
//     的链接谁都打不开」。
//  2. `Authorization: Bearer <token>` —— 集成方在服务端代替终端用户取数。
//
// On success, the user ID is stored in c.Set("share_user_id", userID).
// On failure, it aborts with 401 {code: 2009} (ShareTokenInvalid).
func ShareTokenAuth(svc *service.ShareTokenService) gin.HandlerFunc {
	abortInvalid := func(c *gin.Context) {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    errcode.ShareTokenInvalid,
			"message": errcode.GetMessage(errcode.ShareTokenInvalid),
			"data":    nil,
		})
		c.Abort()
	}

	return func(c *gin.Context) {
		tokenStr := strings.TrimSpace(c.Param("token"))
		if tokenStr == "" {
			authHeader := c.GetHeader("Authorization")
			if authHeader == "" {
				abortInvalid(c)
				return
			}
			trimmed := strings.TrimPrefix(authHeader, "Bearer ")
			if trimmed == authHeader {
				// Missing "Bearer " prefix.
				abortInvalid(c)
				return
			}
			tokenStr = strings.TrimSpace(trimmed)
			if tokenStr == "" {
				abortInvalid(c)
				return
			}
		}

		userID, err := svc.Verify(tokenStr)
		if err != nil {
			abortInvalid(c)
			return
		}

		// Store user ID for downstream handlers.
		c.Set("share_user_id", userID)
		c.Next()
	}
}
