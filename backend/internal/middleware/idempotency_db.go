package middleware

import (
	"bytes"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
)

const (
	// DefaultTTL for idempotency records.
	defaultTTL = 24 * time.Hour
	// MaxSnapshotSize is the max bytes stored for the response snapshot.
	maxSnapshotSize = 4096
)

// IdempotencyDB is a gin middleware that persists idempotency state to the
// database. On first submission it stores the response snapshot; on duplicate
// submissions it returns the cached response immediately without re-executing
// the handler.
//
// The composite key is: method + ":" + path + ":" + key.
func IdempotencyDB(idemRepo *repository.IdempotencyRecordRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		method := c.Request.Method
		path := c.Request.URL.Path

		if !isMutatingMethod(method) {
			c.Next()
			return
		}

		key := c.GetHeader(IdempotencyKeyHeader)
		if key == "" {
			c.Next()
			return
		}

		composite := method + ":" + path + ":" + key
		userID := uint64(0)
		if v, ok := c.Get("user_id"); ok {
			userID = toUint64(v)
		}

		// Check for existing record.
		existing, err := idemRepo.GetByKey(composite)
		if err == nil && existing != nil {
			// Return the cached response snapshot.
			c.Writer.WriteHeader(existing.StatusCode)
			c.Data(existing.StatusCode, "application/json", []byte(existing.ResponseSnapshot))
			c.Abort()
			return
		}

		// Wrap the response writer to capture the response body.
		w := &responseSnapshotWriter{ResponseWriter: c.Writer, status: http.StatusOK}
		c.Writer = w

		c.Next()

		if !w.captured {
			// Handler didn't write a body (e.g. it aborted with an error).
			return
		}

		body := w.buf.Bytes()
		if len(body) > maxSnapshotSize {
			body = body[:maxSnapshotSize]
		}

		record := &model.IdempotencyRecord{
			Key:              composite,
			Endpoint:         path,
			UserID:           userID,
			ResponseSnapshot: string(body),
			StatusCode:       w.status,
			ExpiresAt:        time.Now().Add(defaultTTL),
		}
		// Store the record; if a race condition created it, we ignore the error.
		_ = idemRepo.Create(record)
	}
}

// responseSnapshotWriter captures the response body and status code.
type responseSnapshotWriter struct {
	gin.ResponseWriter
	buf      bytes.Buffer
	status   int
	captured bool
}

func (w *responseSnapshotWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *responseSnapshotWriter) Write(b []byte) (int, error) {
	w.captured = true
	w.buf.Write(b)
	return w.ResponseWriter.Write(b)
}
