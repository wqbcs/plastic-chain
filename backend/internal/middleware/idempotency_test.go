package middleware

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// resetIdempotencyStore replaces the package-level idem with a fresh store
// so that tests remain isolated from each other.
func resetIdempotencyStore(t *testing.T) {
	t.Helper()
	idem = &idempotencyStore{
		entries: make(map[string]idempotencyEntry),
		ttl:     10 * time.Minute,
	}
}

// newTestRouter builds a gin engine with the Idempotency middleware applied to a
// single POST route.
func newTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/submit", Idempotency(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "created"})
	})
	return r
}

// ============================================================================
// TestIsMutatingMethod
// ============================================================================

func TestIsMutatingMethod(t *testing.T) {
	mutating := []string{"POST", "PUT", "PATCH", "DELETE"}
	for _, m := range mutating {
		require.True(t, isMutatingMethod(m), "expected %s to be mutating", m)
	}
	nonMutating := []string{"GET", "HEAD", "OPTIONS"}
	for _, m := range nonMutating {
		require.False(t, isMutatingMethod(m), "expected %s to be non-mutating", m)
	}
}

// ============================================================================
// TestIdempotencyMiddleware
// ============================================================================

func TestIdempotencyMiddleware(t *testing.T) {
	resetIdempotencyStore(t)
	engine := newTestRouter()

	key := "test-key-1"

	// First request should succeed.
	req1 := httptest.NewRequest(http.MethodPost, "/submit", nil)
	req1.Header.Set(IdempotencyKeyHeader, key)
	w1 := httptest.NewRecorder()
	engine.ServeHTTP(w1, req1)
	require.Equal(t, http.StatusOK, w1.Code, "first request should succeed")

	// Duplicate request with the same key should return 409.
	req2 := httptest.NewRequest(http.MethodPost, "/submit", nil)
	req2.Header.Set(IdempotencyKeyHeader, key)
	w2 := httptest.NewRecorder()
	engine.ServeHTTP(w2, req2)
	require.Equal(t, http.StatusConflict, w2.Code, "duplicate request should return 409")

	// Different key should succeed.
	req3 := httptest.NewRequest(http.MethodPost, "/submit", nil)
	req3.Header.Set(IdempotencyKeyHeader, "different-key")
	w3 := httptest.NewRecorder()
	engine.ServeHTTP(w3, req3)
	require.Equal(t, http.StatusOK, w3.Code, "different key should succeed")
}

// ============================================================================
// TestIdempotency_NonMutatingMethod
// ============================================================================

func TestIdempotency_NonMutatingMethod(t *testing.T) {
	resetIdempotencyStore(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/items", Idempotency(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"items": []string{"a", "b"}})
	})

	req := httptest.NewRequest(http.MethodGet, "/items", nil)
	req.Header.Set(IdempotencyKeyHeader, "any-key")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code, "GET should pass through regardless of header")
}

// ============================================================================
// TestIdempotency_NoHeader
// ============================================================================

func TestIdempotency_NoHeader(t *testing.T) {
	resetIdempotencyStore(t)
	engine := newTestRouter()

	// POST without X-Idempotency-Key should always pass through.
	req1 := httptest.NewRequest(http.MethodPost, "/submit", nil)
	w1 := httptest.NewRecorder()
	engine.ServeHTTP(w1, req1)
	require.Equal(t, http.StatusOK, w1.Code)

	req2 := httptest.NewRequest(http.MethodPost, "/submit", nil)
	w2 := httptest.NewRecorder()
	engine.ServeHTTP(w2, req2)
	require.Equal(t, http.StatusOK, w2.Code, "no header = no deduplication")
}

// ============================================================================
// TestIdempotencyDB
// ============================================================================

func setupDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(&model.IdempotencyRecord{}))
	return db
}

func TestIdempotencyDB_FirstRequestSucceeds(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupDB(t)
	repo := repository.NewIdempotencyRecordRepository(db)

	r := gin.New()
	r.POST("/submit", IdempotencyDB(repo), func(c *gin.Context) {
		c.JSON(http.StatusCreated, gin.H{"status": "created"})
	})

	req := httptest.NewRequest(http.MethodPost, "/submit", nil)
	req.Header.Set(IdempotencyKeyHeader, "db-key-1")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)

	// Verify the record was stored.
	record, err := repo.GetByKey("POST:/submit:db-key-1")
	require.NoError(t, err)
	require.Equal(t, "POST:/submit:db-key-1", record.Key)
	require.Equal(t, "/submit", record.Endpoint)
	require.Equal(t, http.StatusCreated, record.StatusCode)
}

func TestIdempotencyDB_DuplicateReturnsCachedResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupDB(t)
	repo := repository.NewIdempotencyRecordRepository(db)

	// Pre-insert a record so the second request hits the cache.
	_ = repo.Create(&model.IdempotencyRecord{
		Key:              "POST:/submit:db-key-2",
		Endpoint:         "/submit",
		UserID:           42,
		ResponseSnapshot: `{"cached":true,"status":"ok"}`,
		StatusCode:       http.StatusOK,
		ExpiresAt:        time.Now().Add(24 * time.Hour),
	})

	r := gin.New()
	handled := false
	r.POST("/submit", IdempotencyDB(repo), func(c *gin.Context) {
		handled = true
		c.JSON(http.StatusCreated, gin.H{"status": "created"})
	})

	req := httptest.NewRequest(http.MethodPost, "/submit", nil)
	req.Header.Set(IdempotencyKeyHeader, "db-key-2")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	// Handler should NOT have been called (aborted on cached hit).
	require.False(t, handled, "handler must not be executed on cached hit")
	require.Equal(t, http.StatusOK, w.Code, "cached response should be returned")

	var body map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Equal(t, "ok", body["status"])
}

func TestIdempotencyDB_NonMutatingMethod(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupDB(t)
	repo := repository.NewIdempotencyRecordRepository(db)

	r := gin.New()
	r.GET("/items", IdempotencyDB(repo), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"items": []string{"x"}})
	})

	req := httptest.NewRequest(http.MethodGet, "/items", nil)
	req.Header.Set(IdempotencyKeyHeader, "any-key")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	// No record should be created for GET.
	_, err := repo.GetByKey("GET:/items:any-key")
	require.Error(t, err, "no record should be created for non-mutating methods")
}

func TestIdempotencyDB_NoHeaderPassThrough(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupDB(t)
	repo := repository.NewIdempotencyRecordRepository(db)

	r := gin.New()
	r.POST("/submit", IdempotencyDB(repo), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req := httptest.NewRequest(http.MethodPost, "/submit", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	// No record without header.
	records, _ := repo.GetByKey("POST:/submit:")
	require.Nil(t, records, "no record should be created when header is absent")
}

func TestIdempotencyDB_WithUserID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupDB(t)
	repo := repository.NewIdempotencyRecordRepository(db)

	// Simulate auth middleware setting user_id
	authMiddleware := func(c *gin.Context) {
		c.Set("user_id", uint64(77))
		c.Next()
	}

	r := gin.New()
	r.POST("/submit", authMiddleware, IdempotencyDB(repo), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req := httptest.NewRequest(http.MethodPost, "/submit", nil)
	req.Header.Set(IdempotencyKeyHeader, "user-key-1")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	// Verify the record was stored with the user ID.
	record, err := repo.GetByKey("POST:/submit:user-key-1")
	require.NoError(t, err)
	require.Equal(t, uint64(77), record.UserID)
}

// ============================================================================
// TestResponseSnapshotWriter
// ============================================================================

func TestResponseSnapshotWriter_WriteHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	resp := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(resp)
	c.Request = httptest.NewRequest(http.MethodPost, "/test", nil)

	sw := &responseSnapshotWriter{ResponseWriter: c.Writer, status: http.StatusOK}
	c.Writer = sw

	sw.WriteHeader(http.StatusCreated)
	require.Equal(t, http.StatusCreated, sw.status)
}

func TestResponseSnapshotWriter_Write(t *testing.T) {
	gin.SetMode(gin.TestMode)
	resp := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(resp)

	sw := &responseSnapshotWriter{ResponseWriter: c.Writer, status: http.StatusOK}

	n, err := sw.Write([]byte(`{"key":"value"}`))
	require.NoError(t, err)
	require.Equal(t, 15, n)
	require.True(t, sw.captured)
	require.Equal(t, `{"key":"value"}`, sw.buf.String())
}

func TestResponseSnapshotWriter_MultipleWrites(t *testing.T) {
	gin.SetMode(gin.TestMode)
	resp := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(resp)

	sw := &responseSnapshotWriter{ResponseWriter: c.Writer, status: http.StatusOK}

	sw.Write([]byte("hello"))
	sw.Write([]byte(" "))
	sw.Write([]byte("world"))

	require.True(t, sw.captured)
	require.Equal(t, "hello world", sw.buf.String())
}

func TestResponseSnapshotWriter_CapsBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupDB(t)
	repo := repository.NewIdempotencyRecordRepository(db)

	// Create a body larger than maxSnapshotSize (4096 bytes).
	largeBody := bytes.Repeat([]byte("x"), maxSnapshotSize+100)

	r := gin.New()
	r.POST("/large", IdempotencyDB(repo), func(c *gin.Context) {
		c.Data(http.StatusOK, "application/octet-stream", largeBody)
	})

	req := httptest.NewRequest(http.MethodPost, "/large", nil)
	req.Header.Set(IdempotencyKeyHeader, "large-key")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)

	record, err := repo.GetByKey("POST:/large:large-key")
	require.NoError(t, err)
	require.LessOrEqual(t, len(record.ResponseSnapshot), maxSnapshotSize)
}
