package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/plastic-chain/backend/internal/service/saas"
)

func TestQuotaCheckMiddleware_ActiveTenant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(QuotaCheckMiddleware(func(tenantID uint64) (*saas.Tenant, error) {
		return &saas.Tenant{
			ID:                     tenantID,
			Status:                 "ACTIVE",
			CurrentAPIUseCount:     100,
			CurrentPassportCount:   50,
		}, nil
	}))
	r.GET("/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req, _ := http.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("X-Tenant-ID", "1")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestQuotaCheckMiddleware_SuspendedTenant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("tenant_id", uint64(1))
		c.Next()
	})
	r.Use(QuotaCheckMiddleware(func(tenantID uint64) (*saas.Tenant, error) {
		return &saas.Tenant{
			ID:     tenantID,
			Status: "SUSPENDED",
		}, nil
	}))
	r.GET("/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req, _ := http.NewRequest(http.MethodGet, "/test", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusForbidden, w.Code)
}

func TestQuotaCheckMiddleware_ExceededAPI(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("tenant_id", uint64(1))
		c.Next()
	})
	r.Use(QuotaCheckMiddleware(func(tenantID uint64) (*saas.Tenant, error) {
		return &saas.Tenant{
			ID:                 tenantID,
			Status:             "ACTIVE",
			CurrentAPIUseCount: 10001,
		}, nil
	}))
	r.GET("/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req, _ := http.NewRequest(http.MethodGet, "/test", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusTooManyRequests, w.Code)
}

func TestQuotaCheckMiddleware_ExceededPassport(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("tenant_id", uint64(1))
		c.Next()
	})
	r.Use(QuotaCheckMiddleware(func(tenantID uint64) (*saas.Tenant, error) {
		return &saas.Tenant{
			ID:                   tenantID,
			Status:               "ACTIVE",
			CurrentPassportCount: 1001,
		}, nil
	}))
	r.GET("/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req, _ := http.NewRequest(http.MethodGet, "/test", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusTooManyRequests, w.Code)
}

func TestQuotaHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("tenant_id", uint64(1))
		c.Next()
	})
	r.Use(QuotaHeaders())
	r.GET("/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req, _ := http.NewRequest(http.MethodGet, "/test", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "passed", w.Header().Get("X-Quota-Check"))
	require.NotEmpty(t, w.Header().Get("X-RateLimit-Reset"))
}

func TestQuotaHeaders_NoTenant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(QuotaHeaders())
	r.GET("/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req, _ := http.NewRequest(http.MethodGet, "/test", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	require.Empty(t, w.Header().Get("X-Quota-Check"))
}
