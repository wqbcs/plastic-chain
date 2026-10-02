package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestFmtAuditEntry(t *testing.T) {
	entry := auditEntry{
		Timestamp:   "2026-01-01T00:00:00Z",
		Method:      "POST",
		Path:        "/api/v1/admin/users",
		IP:          "192.168.1.1",
		AdminID:     1,
		Role:        "admin",
		StatusCode:  200,
		PayloadHash: "abc123",
	}
	output := fmtAuditEntry(entry)
	require.Contains(t, output, `"method":"POST"`)
	require.Contains(t, output, `"path":"/api/v1/admin/users"`)
	require.Contains(t, output, `"admin_id":1`)
	require.Contains(t, output, `"status":200`)
	require.Contains(t, output, `"payload_hash":"abc123"`)
}

func TestFmtAuditEntry_EmptyHash(t *testing.T) {
	entry := auditEntry{
		Timestamp:  "2026-01-01T00:00:00Z",
		Method:     "POST",
		Path:       "/api/v1/admin/test",
		IP:         "10.0.0.1",
		AdminID:    2,
		Role:       "superadmin",
		StatusCode: 201,
	}
	output := fmtAuditEntry(entry)
	require.Contains(t, output, `"role":"superadmin"`)
	require.Contains(t, output, `"status":201`)
}

func TestAuditLog_Middleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("admin_id", uint64(1))
		c.Set("role", "admin")
		c.Next()
	})
	r.Use(AuditLog())
	r.POST("/api/v1/admin/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req, _ := http.NewRequest(http.MethodPost, "/api/v1/admin/test", nil)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestAuditLog_NonAdminPath(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(AuditLog())
	r.POST("/api/v1/users/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req, _ := http.NewRequest(http.MethodPost, "/api/v1/users/test", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestAuditLog_NonWriteMethod(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(AuditLog())
	r.GET("/api/v1/admin/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req, _ := http.NewRequest(http.MethodGet, "/api/v1/admin/test", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
}
