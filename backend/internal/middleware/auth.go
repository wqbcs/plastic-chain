package middleware

import (
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/pkg/jwt"
)

// testLoggerSink, when non-nil, receives the JSON log line instead of
// println(). Set it in tests to capture output without fighting stderr.
var testLoggerSink func(line string)

// defaultCORSOrigins 是本地开发与内网部署的兜底白名单。
//
// 为什么保留默认值而不是改成「只认环境变量」：这份列表是现存 dev 环境能跑起来的
// 隐式契约，删掉会让所有本地前端突然全挂。所以在它之上叠加 CORS_ALLOWED_ORIGINS，
// 而不是取代它。
var defaultCORSOrigins = []string{
	"https://admin.plastic-chain.local",
	"http://localhost:5173",
	"http://localhost:5174", // 管理后台 dev（frontend-mini-component，vite 默认端口）
	"http://localhost:5175", // 5174 被占用时 Vite 自动回落端口
	"http://localhost:3000",
}

// corsAllowedOrigins 返回「默认白名单 ∪ CORS_ALLOWED_ORIGINS（逗号分隔）」。
//
// 为什么要有环境变量：白名单写死在代码里时，把 dev server 换到别的端口（比如
// 8113）就会出现最难受的一种故障 —— 浏览器里所有接口都失败，页面上只有一句
// 「出错了，请点击重试」，因为 CORS 拒绝时后端连 Access-Control-Allow-Origin 都
// 不返回，浏览器把真实原因藏起来了。端口不该需要改代码才能用。
func corsAllowedOrigins() []string {
	out := make([]string, 0, len(defaultCORSOrigins)+4)
	out = append(out, defaultCORSOrigins...)
	for _, raw := range strings.Split(os.Getenv("CORS_ALLOWED_ORIGINS"), ",") {
		o := strings.TrimSpace(raw)
		if o == "" {
			continue
		}
		dup := false
		for _, known := range out {
			if known == o {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, o)
		}
	}
	return out
}

// CORS enables cross-origin requests from allowed origins
func CORS() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		allowed := false
		for _, o := range corsAllowedOrigins() {
			if origin == o || origin == "" {
				c.Header("Access-Control-Allow-Origin", origin)
				allowed = true
				break
			}
		}

		// 拒绝时留一条日志：浏览器端只会看到「CORS 错误」，看不到被拒的 origin，
		// 没有这行日志就只能靠猜。只在 development 打，prod 不因扫描器噪音刷屏。
		if !allowed && os.Getenv("APP_ENV") == "development" {
			println("cors_rejected_origin", origin, "path", c.Request.URL.Path)
		}
		c.Header("Vary", "Origin")

		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Requested-With")
		c.Header("Access-Control-Allow-Credentials", "true")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}

// Logger provides structured JSON logging for each request
func Logger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path

		c.Next()

		latency := time.Since(start)
		status := c.Writer.Status()

		logLevel := "info"
		if status >= 500 {
			logLevel = "error"
		} else if status >= 400 {
			logLevel = "warn"
		}

		line := `{"level":"` + logLevel + `","path":"` + path + `","status":` + strconv.Itoa(status) + `,"latency_ms":` + strconv.FormatInt(latency.Milliseconds(), 10) + `}`
		if testLoggerSink != nil {
			testLoggerSink(line)
		} else {
			println(line)
		}
	}
}

// AuthRequired validates Bearer JWT tokens for authenticated routes
func AuthRequired() gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.JSON(401, gin.H{"code": 2001, "message": "missing authorization header"})
			c.Abort()
			return
		}

		tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
		if tokenStr == authHeader {
			c.JSON(401, gin.H{"code": 2001, "message": "invalid token format"})
			c.Abort()
			return
		}

		claims, err := jwt.ParseAccessToken(tokenStr)
		if err != nil {
			c.JSON(401, gin.H{"code": 2002, "message": "token expired or invalid"})
			c.Abort()
			return
		}

		c.Set("user_id", claims.UserID)
		c.Set("role", claims.Role)
		c.Next()
	}
}

// AdminAuth validates admin-level JWT tokens
func AdminAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.JSON(401, gin.H{"code": 2001, "message": "missing authorization header"})
			c.Abort()
			return
		}

		tokenStr := strings.TrimPrefix(authHeader, "Bearer ")

		claims, err := jwt.ParseAccessToken(tokenStr)
		if err != nil {
			c.JSON(401, gin.H{"code": 2002, "message": "token expired or invalid"})
			c.Abort()
			return
		}

		if claims.Role != "admin" && claims.Role != "super_admin" {
			c.JSON(403, gin.H{"code": 3001, "message": "admin access required"})
			c.Abort()
			return
		}

		c.Set("admin_id", claims.UserID)
		c.Set("role", claims.Role)
		c.Next()
	}
}

// MAdminAuth validates M-end (recovery point manager) tokens
func MAdminAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.JSON(401, gin.H{"code": 2001, "message": "missing authorization header"})
			c.Abort()
			return
		}

		tokenStr := strings.TrimPrefix(authHeader, "Bearer ")

		claims, err := jwt.ParseAccessToken(tokenStr)
		if err != nil {
			c.JSON(401, gin.H{"code": 2002, "message": "token expired or invalid"})
			c.Abort()
			return
		}

		if claims.Role != "manager" && claims.Role != "recycler" {
			c.JSON(403, gin.H{"code": 3003, "message": "M-end access required"})
			c.Abort()
			return
		}

		c.Set("m_admin_id", claims.UserID)
		c.Set("m_role", claims.Role)
		c.Next()
	}
}
