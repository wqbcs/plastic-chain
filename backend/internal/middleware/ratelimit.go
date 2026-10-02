package middleware

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"

	"github.com/plastic-chain/backend/pkg/response"
)

// clientLimiter pairs a token-bucket limiter with the last time it was seen so
// the background cleanup goroutine can evict idle limiters.
type clientLimiter struct {
	limiter *rate.Limiter
	// mu guards lastSeen, which is concurrently read by the background cleanup
	// goroutine and written by request handlers. sync.Map only protects the
	// pointer stored in the map, not the fields of the pointed-to struct.
	mu       sync.Mutex
	lastSeen time.Time
}

// idleTTL is how long a per-key limiter may go unused before being evicted.
const idleTTL = 10 * time.Minute

// RateLimit returns a gin middleware that enforces a per-key token-bucket rate
// limit using golang.org/x/time/rate. Each key (typically a client IP) gets its
// own limiter; limiters not seen for idleTTL are evicted by a background
// goroutine. Exceeding the limit yields HTTP 429 with a Retry-After header
// (seconds) and a JSON error envelope via pkg/response.
//
// rps is the sustained request rate (tokens/second); burst is the maximum
// number of requests allowed in a single burst. keyFunc extracts the limiter
// key from the request (e.g. client IP).
func RateLimit(rps float64, burst int, keyFunc func(*gin.Context) string) gin.HandlerFunc {
	limiters := &sync.Map{}

	// Background cleanup: drop limiters that have not been used for idleTTL.
	go func() {
		ticker := time.NewTicker(idleTTL)
		defer ticker.Stop()
		for range ticker.C {
			now := time.Now()
			limiters.Range(func(key, value interface{}) bool {
				cl, ok := value.(*clientLimiter)
				if !ok {
					limiters.Delete(key)
					return true
				}
				cl.mu.Lock()
				stale := now.Sub(cl.lastSeen) > idleTTL
				cl.mu.Unlock()
				if stale {
					limiters.Delete(key)
				}
				return true
			})
		}
	}()

	return func(c *gin.Context) {
		key := keyFunc(c)

		val, ok := limiters.Load(key)
		var cl *clientLimiter
		if !ok {
			cl = &clientLimiter{
				limiter:  rate.NewLimiter(rate.Limit(rps), burst),
				lastSeen: time.Now(),
			}
			actual, loaded := limiters.LoadOrStore(key, cl)
			if loaded {
				// Another request created the limiter first; use that one.
				cl = actual.(*clientLimiter)
			}
		} else {
			cl = val.(*clientLimiter)
		}
		cl.mu.Lock()
		cl.lastSeen = time.Now()
		cl.mu.Unlock()

		// Reserve a token. If a token is immediately available, delay is zero
		// and we proceed. Otherwise we cancel the reservation and reject.
		reservation := cl.limiter.Reserve()
		if !reservation.OK() {
			response.Error(c, http.StatusTooManyRequests, "rate limit exceeded")
			c.Abort()
			return
		}
		delay := reservation.Delay()
		if delay > 0 {
			reservation.Cancel()
			retryAfter := int(math.Ceil(delay.Seconds()))
			if retryAfter < 1 {
				retryAfter = 1
			}
			c.Header("Retry-After", strconv.Itoa(retryAfter))
			response.Error(c, http.StatusTooManyRequests, "rate limit exceeded")
			c.Abort()
			return
		}

		c.Next()
	}
}
