package middleware

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/pkg/jwt"
)

// testLoggerSink, when non-nil, receives the JSON log line instead of
// println(). Set it in tests to capture output without fighting stderr.
var testLoggerSink func(line string)

// CORS enables cross-origin requests from allowed origins
func CORS() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		allowedOrigins := []string{
			"https://admin.plastic-chain.local",
			"http://localhost:5173",
			"http://localhost:5174", // 管理后台 dev（frontend-mini-component，vite 默认端口）
			"http://localhost:5175", // 5174 被占用时 Vite 自动回落端口
			"http://localhost:3000",
		}

		for _, o := range allowedOrigins {
			if origin == o || origin == "" {
				c.Header("Access-Control-Allow-Origin", origin)
				break
			}
		}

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
