package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"github.com/gin-gonic/gin"
)

// TraceIDHeader is the header used to carry a request-level trace identifier.
const TraceIDHeader = "X-Trace-Id"

// TraceID injects a deterministic per-request trace ID into the gin context,
// so subsequent middleware (e.g. AuditLog) can correlate request lifecycle events.
// If the client already supplied one via X-Trace-Id, we reuse it; otherwise we
// generate a fresh 16-byte hex ID so every request has a unique identifier.
func TraceID() gin.HandlerFunc {
	return func(c *gin.Context) {
		existing := c.GetHeader(TraceIDHeader)
		if existing != "" {
			c.Set("trace_id", existing)
			c.Next()
			return
		}
		b := make([]byte, 16)
		if _, err := rand.Read(b); err != nil {
			// Fallback to a zero-ID on truly exceptional crypto failures.
			c.Set("trace_id", "0000000000000000")
		} else {
			c.Set("trace_id", hex.EncodeToString(b))
		}
		c.Next()
	}
}

// GetTraceID safely extracts the trace ID from the context.
func GetTraceID(c *gin.Context) string {
	if v, ok := c.Get("trace_id"); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}
