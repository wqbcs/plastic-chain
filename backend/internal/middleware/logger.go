package middleware

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

// testStructuredLoggerSink, when non-nil, receives the JSON log line instead of
// println(). Set it in tests to capture output without fighting stderr.
var testStructuredLoggerSink func(line string)

// LogEntry represents a structured log entry
type LogEntry struct {
	Level    string `json:"level"`
	Path     string `json:"path"`
	Method   string `json:"method"`
	Status   int    `json:"status"`
	Latency  int64  `json:"latency_ms"`
	UserID   string `json:"user_id,omitempty"`
	ClientIP string `json:"client_ip,omitempty"`
	Error    string `json:"error,omitempty"`
}

// StructuredLogger provides JSON-structured logging
func StructuredLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path

		c.Next()

		latency := time.Since(start).Milliseconds()
		status := c.Writer.Status()

		level := "info"
		if status >= 500 {
			level = "error"
		} else if status >= 400 {
			level = "warn"
		}

		entry := LogEntry{
			Level:    level,
			Path:     path,
			Method:   c.Request.Method,
			Status:   status,
			Latency:  latency,
			UserID:   formatUserID(c),
			ClientIP: c.ClientIP(),
		}

		if len(c.Errors) > 0 {
			entry.Error = c.Errors.ByType(gin.ErrorTypePrivate).String()
		}

		line := formatJSON(entry)
		if testStructuredLoggerSink != nil {
			testStructuredLoggerSink(line)
		} else {
			println(line)
		}
	}
}

func formatUserID(c *gin.Context) string {
	if uid, exists := c.Get("user_id"); exists {
		return strconv.FormatUint(uid.(uint64), 10)
	}
	return ""
}

func formatJSON(e LogEntry) string {
	return `{` +
		`"level":"` + e.Level + `",` +
		`"path":"` + e.Path + `",` +
		`"method":"` + e.Method + `",` +
		`"status":` + strconv.Itoa(e.Status) + `,` +
		`"latency_ms":` + strconv.FormatInt(e.Latency, 10) + `,` +
		`"client_ip":"` + e.ClientIP + `"` +
		`}`
}
