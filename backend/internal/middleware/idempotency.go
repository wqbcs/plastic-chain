package middleware

import (
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/pkg/response"
)

// IdempotencyKeyHeader is the HTTP header clients must supply to identify a
// unique submission.
const IdempotencyKeyHeader = "X-Idempotency-Key"

type idempotencyEntry struct {
	expiresAt time.Time
}

// idempotencyStore holds in-memory idempotency keys with a TTL. Keys older
// than ttl are evicted by a background goroutine.
type idempotencyStore struct {
	mu      sync.Mutex
	entries map[string]idempotencyEntry
	ttl     time.Duration
}

var idem *idempotencyStore

func initIdempotency() {
	idem = &idempotencyStore{
		entries: make(map[string]idempotencyEntry),
		ttl:     10 * time.Minute,
	}
	go idem.cleanupLoop()
}

func (s *idempotencyStore) cleanupLoop() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		s.evict()
	}
}

func (s *idempotencyStore) evict() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for k, v := range s.entries {
		if now.After(v.expiresAt) {
			delete(s.entries, k)
		}
	}
}

// tryInsert returns true when the key was not already present (first submission).
// Returns false when the key is still valid (duplicate).
func (s *idempotencyStore) tryInsert(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.entries[key]; exists {
		return false
	}
	s.entries[key] = idempotencyEntry{expiresAt: time.Now().Add(s.ttl)}
	return true
}

func init() {
	initIdempotency()
}

// Idempotency is a gin middleware that rejects duplicate mutating requests
// carrying the same X-Idempotency-Key header.
func Idempotency() gin.HandlerFunc {
	return func(c *gin.Context) {
		method := c.Request.Method
		path := c.Request.URL.Path

		if !isMutatingMethod(method) {
			c.Next()
			return
		}

		key := c.GetHeader(IdempotencyKeyHeader)
		if key == "" {
			// Client opted out of idempotency; allow the request.
			c.Next()
			return
		}

		composite := method + ":" + path + ":" + key
		if !idem.tryInsert(composite) {
			response.Error(c, http.StatusConflict, "duplicate submission; idempotency key already consumed")
			c.Abort()
			return
		}

		c.Next()
	}
}

func isMutatingMethod(method string) bool {
	switch method {
	case "POST", "PUT", "PATCH", "DELETE":
		return true
	}
	return false
}
