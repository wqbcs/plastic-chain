package middleware

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
)

// newTestEngine builds a tiny gin engine with the rate limiter applied to a
// single route, keyed by the X-Client-IP header (defaults to 127.0.0.1).
func newTestEngine(rps float64, burst int) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	limiter := RateLimit(rps, burst, func(c *gin.Context) string {
		ip := c.GetHeader("X-Client-IP")
		if ip == "" {
			ip = "127.0.0.1"
		}
		return ip
	})
	r.GET("/limited", limiter, func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})
	return r
}

func TestRateLimitAllowsBurstThen429(t *testing.T) {
	rps := 1000.0 / 60.0 // high sustained rate, low burst to isolate burst behaviour
	burst := 2
	engine := newTestEngine(rps, burst)

	// Burst requests succeed.
	for i := 0; i < burst; i++ {
		req := httptest.NewRequest(http.MethodGet, "/limited", nil)
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("request %d within burst expected 200, got %d", i, w.Code)
		}
	}

	// The next request exceeds the burst and must be rejected with 429.
	req := httptest.NewRequest(http.MethodGet, "/limited", nil)
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after burst, got %d", w.Code)
	}
	if w.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on 429")
	}
}

func TestRateLimitKeysAreIndependentPerIP(t *testing.T) {
	engine := newTestEngine(1000.0/60.0, 2)

	doRequest := func(ip string) int {
		req := httptest.NewRequest(http.MethodGet, "/limited", nil)
		if ip != "" {
			req.Header.Set("X-Client-IP", ip)
		}
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		return w.Code
	}

	// IP-A exhausts its burst.
	if code := doRequest("10.0.0.1"); code != http.StatusOK {
		t.Fatalf("ip A req1 expected 200 got %d", code)
	}
	if code := doRequest("10.0.0.1"); code != http.StatusOK {
		t.Fatalf("ip A req2 expected 200 got %d", code)
	}
	if code := doRequest("10.0.0.1"); code != http.StatusTooManyRequests {
		t.Fatalf("ip A req3 expected 429 got %d", code)
	}

	// IP-B has its own independent budget and is unaffected.
	if code := doRequest("10.0.0.2"); code != http.StatusOK {
		t.Fatalf("ip B req1 expected 200 (independent), got %d", code)
	}

	// Concurrent requests from the same IP must share one limiter instance.
	var wg sync.WaitGroup
	codes := make([]int, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i] = doRequest("10.0.0.3")
		}(i)
	}
	wg.Wait()
	// With rps high and burst 2, at most 2 should succeed.
	okCount := 0
	for _, c := range codes {
		if c == http.StatusOK {
			okCount++
		}
	}
	if okCount > 2 {
		t.Fatalf("expected at most burst(2) OK for shared IP, got %d", okCount)
	}
}
