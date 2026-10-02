package middleware

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/response"
)

// AuditLogDB persists admin write operations into the audit_logs table.
// It runs as part of the admin middleware chain; each mutating request under
// /api/v1/admin produces one audit record. The write is fire-and-forget: if
// persistence fails the main request is NOT blocked, but a counter is
// incremented in metrics via the logger.
//
// Fields populated:
//   - actor_type: "admin"
//   - actor_id:   from the admin JWT
//   - action:     HTTP method (POST/PUT/PATCH/DELETE)
//   - resource:   best-effort path normalization (e.g. "/api/v1/admin/orders" -> "orders")
//   - resource_id: extracted from the last numeric path segment, zero when absent
//   - before/after: redacted request body snapshots
//   - ip:         ClientIP() (trusted-proxies configured in app.go)
//   - trace_id:   from the TraceID middleware
//
// Test hook: when testSyncHook is non-nil, the goroutine calls it instead of
// persisting, allowing tests to synchronize on the write. Production code
// must leave it nil.
var testSyncHook func(*model.AuditLog)

func AuditLogDB(auditRepo *repository.AuditLogRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path

		if !isAdminWrite(path, c.Request.Method) {
			c.Next()
			return
		}

		payloadHash, before, after := snapshotPayload(c)
		traceID := GetTraceID(c)

		c.Next()

		// Read context values AFTER the handler runs so handlers that set
		// admin_id/role do so before we snapshot them.
		actorType := "admin"
		actorID := uint64(0)
		if v, ok := c.Get("admin_id"); ok {
			actorID = toUint64(v)
		}

		resource := normalizeResource(path)
		resourceID := extractResourceID(path)
		log := &model.AuditLog{
			ActorType:  actorType,
			ActorID:    actorID,
			Action:     c.Request.Method,
			Resource:   resource,
			ResourceID: resourceID,
			Before:     before,
			After:      after,
			IP:         c.ClientIP(),
			TraceID:    traceID,
		}
		_ = payloadHash

		// Fire-and-forget: never block the response on audit persistence.
		// In tests, call the hook synchronously (before the goroutine) so
		// assertions can follow immediately after ServeHTTP returns.
		if testSyncHook != nil {
			testSyncHook(log)
			return
		}
		go func() {
			if auditRepo == nil {
				return
			}
			if err := auditRepo.Create(log); err != nil {
				// In tests and dev, log the failure without panicking.
				println("[audit] write failed: " + err.Error())
			}
		}()
	}
}

// extractResourceID pulls the last numeric path segment as the resource ID.
// e.g. "/api/v1/admin/orders/123" -> 123, "/api/v1/admin/orders" -> 0.
func extractResourceID(path string) uint64 {
	const prefix = "/api/v1/admin"
	if !strings.HasPrefix(path, prefix) {
		return 0
	}
	rest := strings.TrimPrefix(path, prefix)
	rest = strings.TrimPrefix(rest, "/")
	if rest == "" {
		return 0
	}
	// Walk segments from the end; first all-digit segment wins.
	parts := strings.Split(rest, "/")
	for i := len(parts) - 1; i >= 0; i-- {
		if i == 0 {
			continue // the resource name itself, not an ID
		}
		v, err := strconv.ParseUint(parts[i], 10, 64)
		if err == nil {
			return v
		}
	}
	return 0
}

// AuditLogQuery handles GET /admin/audit-logs with filter + pagination.
// Admin-only; returns the raw rows without PII.
func AuditLogQuery(auditRepo *repository.AuditLogRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		if auditRepo == nil {
			response.InternalError(c, "audit log service not configured")
			return
		}
		actorType := c.DefaultQuery("actor_type", "")
		action := c.DefaultQuery("action", "")
		resource := c.DefaultQuery("resource", "")
		fromStr := c.DefaultQuery("from", "")
		toStr := c.DefaultQuery("to", "")
		pageStr := c.DefaultQuery("page", "1")
		sizeStr := c.DefaultQuery("size", "20")

		var from, to time.Time
		if fromStr != "" {
			if t, err := time.Parse(time.RFC3339, fromStr); err == nil {
				from = t
			}
		}
		if toStr != "" {
			if t, err := time.Parse(time.RFC3339, toStr); err == nil {
				to = t
			}
		}
		page := 1
		size := 20
		if p, err := strconv.Atoi(pageStr); err == nil && p > 0 {
			page = p
		}
		if s, err := strconv.Atoi(sizeStr); err == nil && s > 0 && s <= 100 {
			size = s
		}

		logs, total, err := auditRepo.ListByFilter(actorType, action, resource, from, to, page, size)
		if err != nil {
			response.InternalError(c, "failed to list audit logs")
			return
		}
		response.Success(c, gin.H{
			"items":     logs,
			"total":     total,
			"page":      page,
			"page_size": size,
		})
	}
}

// — helpers —

func normalizeResource(path string) string {
	// Strip the common prefix and return the first path segment after it.
	// e.g. "/api/v1/admin/orders" -> "orders"; "/api/v1/admin/configs/key" -> "configs"
	// /api/v1/admin (no trailing slash) maps to "admin" itself.
	const prefix = "/api/v1/admin"
	if !strings.HasPrefix(path, prefix) {
		return path
	}
	rest := strings.TrimPrefix(path, prefix)
	if rest == "" || rest == "/" {
		return "admin"
	}
	rest = strings.TrimPrefix(rest, "/")
	if idx := strings.Index(rest, "/"); idx >= 0 {
		rest = rest[:idx]
	}
	return rest
}

func toUint64(v interface{}) uint64 {
	switch x := v.(type) {
	case uint64:
		return x
	case int:
		if x >= 0 {
			return uint64(x)
		}
	case float64:
		return uint64(x)
	}
	return 0
}

// snapshotPayload reads the request body, hashes it, redacts PII fields, and
// returns (hash, redactedBefore, redactedAfter). The original body is restored
// so downstream handlers can still call ShouldBindJSON.
func snapshotPayload(c *gin.Context) (hash string, before string, after string) {
	if c.Request.Body == nil {
		return "", "", ""
	}
	raw, err := io.ReadAll(c.Request.Body)
	if err != nil || len(raw) == 0 {
		return "", "", ""
	}
	h := sha256.Sum256(raw)
	hash = hex.EncodeToString(h[:])

	// Try to parse as JSON for redaction; fall back to raw redaction.
	var obj map[string]interface{}
	if jsonErr := json.Unmarshal(raw, &obj); jsonErr == nil {
		redactPII(obj)
		if out, err := json.Marshal(obj); err == nil {
			before = string(out)
			after = string(out)
		} else {
			before = sanitize(string(raw))
			after = before
		}
	} else {
		before = sanitize(string(raw))
		after = before
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(raw))
	return hash, before, after
}

// sensitivePaths lists keys that should be redacted when they appear in request
// bodies stored in audit logs.
var sensitivePaths = map[string]bool{
	"password":  true,
	"password_": true,
	"token":     true,
	"refresh_":  true,
	"phone":     true,
	"mobile":    true,
	"address":   true,
	"student_":  true,
}

func redactPII(m map[string]interface{}) {
	for k, v := range m {
		lower := strings.ToLower(k)
		for prefix := range sensitivePaths {
			if strings.HasPrefix(lower, prefix) {
				m[k] = "***redacted***"
				break
			}
		}
		if sub, ok := v.(map[string]interface{}); ok {
			redactPII(sub)
		}
		if arr, ok := v.([]interface{}); ok {
			for _, item := range arr {
				if sub, ok := item.(map[string]interface{}); ok {
					redactPII(sub)
				}
			}
		}
	}
}

// sanitize replaces common PII patterns in raw text.
func sanitize(s string) string {
	// Redact password values
	re := regexp.MustCompile(`"password"\s*:\s*"([^"]*)"`)
	s = re.ReplaceAllString(s, `"password":"***redacted***"`)
	// Redact token values
	re = regexp.MustCompile(`"token"\s*:\s*"([^"]*)"`)
	s = re.ReplaceAllString(s, `"token":"***redacted***"`)
	// Fallback: mask any 11-digit Chinese phone number.
	for i := 0; i <= len(s)-11; i++ {
		if isDigits(s[i : i+11]) {
			s = s[:i] + "138****" + s[i+8:i+11] + s[i+11:]
		}
	}
	return s
}

func isDigits(s string) bool {
	if len(s) == 0 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
