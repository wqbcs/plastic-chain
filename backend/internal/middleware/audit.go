package middleware

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

// auditEntry is a simplified audit log record written by AuditLog().
type auditEntry struct {
	Timestamp   string `json:"timestamp"`
	Method      string `json:"method"`
	Path        string `json:"path"`
	IP          string `json:"client_ip"`
	AdminID     uint64 `json:"admin_id"`
	Role        string `json:"role"`
	StatusCode  int    `json:"status"`
	PayloadHash string `json:"payload_hash,omitempty"`
}

func fmtAuditEntry(e auditEntry) string {
	return `{` +
		`"timestamp":"` + e.Timestamp + `",` +
		`"method":"` + e.Method + `",` +
		`"path":"` + e.Path + `",` +
		`"client_ip":"` + e.IP + `",` +
		`"admin_id":` + strconv.FormatUint(e.AdminID, 10) + `,` +
		`"role":"` + e.Role + `",` +
		`"status":` + strconv.Itoa(e.StatusCode) + `,` +
		`"payload_hash":"` + e.PayloadHash + `"}`
}

// AuditLog logs admin write operations to stdout as structured JSON.
// It is intended to run as part of the admin middleware chain; each mutating
// request under /api/v1/admin produces one audit line.
func AuditLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path

		if !isAdminWrite(path, c.Request.Method) {
			c.Next()
			return
		}

		// Snapshot the request body so we can hash it and then restore the body
		// for the handler's ShouldBindJSON.
		payloadHash := ""
		if c.Request.Body != nil {
			raw, err := io.ReadAll(c.Request.Body)
			if err == nil && len(raw) > 0 {
				h := sha256.Sum256(raw)
				payloadHash = hex.EncodeToString(h[:])
				c.Request.Body = io.NopCloser(bytes.NewReader(raw))
			}
		}

		c.Next()

		adminID, _ := c.Get("admin_id")
		adminUint64, _ := adminID.(uint64)
		role, _ := c.Get("role")
		roleStr, _ := role.(string)

		entry := auditEntry{
			Timestamp:   start.Format(time.RFC3339),
			Method:      c.Request.Method,
			Path:        path,
			IP:          c.ClientIP(),
			AdminID:     adminUint64,
			Role:        roleStr,
			StatusCode:  c.Writer.Status(),
			PayloadHash: payloadHash,
		}
		println(fmtAuditEntry(entry))
	}
}

func isAdminWrite(path, method string) bool {
	if len(path) < 13 || path[:13] != "/api/v1/admin" {
		return false
	}
	switch method {
	case "POST", "PUT", "PATCH", "DELETE":
		return true
	}
	return false
}
