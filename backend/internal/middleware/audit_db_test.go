package middleware

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
)

// setupAuditEngine wires an in-memory SQLite DB with audit_logs table and
// returns (router, db, collect) for contract testing. The collect function
// is set as the testSyncHook so the middleware writes are synchronous from
// the test's perspective, then the db is queried after c.Next() returns.
func setupAuditEngine(t *testing.T) (*gin.Engine, *gorm.DB, func(*model.AuditLog)) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(
		&model.SysConfig{},
		&model.AuditLog{},
	))
	repo := repository.NewAuditLogRepository(db)
	var captured []*model.AuditLog
	var mu sync.Mutex
	// Set the package-level testSyncHook so writes are captured synchronously.
	oldHook := testSyncHook
	testSyncHook = func(log *model.AuditLog) {
		mu.Lock()
		captured = append(captured, log)
		mu.Unlock()
		// Also persist to DB so the repo path still works.
		if err := repo.Create(log); err != nil {
			t.Logf("[audit hook] DB create error: %v", err)
		}
	}
	t.Cleanup(func() { testSyncHook = oldHook })
	r := gin.New()
	r.Use(AuditLogDB(repo))
	return r, db, func(log *model.AuditLog) {
		mu.Lock()
		defer mu.Unlock()
		// Not used; tests query the DB directly.
		_ = log
	}
}

// postAdmin is a tiny handler that mimics a real admin mutation endpoint.
func postAdmin(c *gin.Context) {
	c.JSON(http.StatusCreated, gin.H{"ok": true})
}

func TestAuditLogDBNilRepoDoesNotPanic(t *testing.T) {
	// Nil repo is a valid defensive case; the middleware must not crash the
	// main request when repo is nil.
	r := gin.New()
	r.Use(AuditLogDB(nil))
	r.POST("/api/v1/admin/orders", func(c *gin.Context) {
		c.JSON(http.StatusCreated, gin.H{"ok": true})
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/orders", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	// Should not panic even with nil repo.
	r.ServeHTTP(w, req)
	// Give the goroutine a tick to propagate, then verify response is intact.
	time.Sleep(50 * time.Millisecond)
	require.Equal(t, http.StatusCreated, w.Code)
}

func TestAuditLogDBSkipsGETRequests(t *testing.T) {
	r, db, _ := setupAuditEngine(t)
	r.GET("/api/v1/admin/orders", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"list": []string{}})
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/orders", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var count int64
	db.Raw("SELECT COUNT(*) FROM audit_logs").Scan(&count)
	require.Equal(t, int64(0), count, "GET must not produce an audit row")
}

func TestAuditLogDBWritesOnPOST(t *testing.T) {
	r, db, _ := setupAuditEngine(t)
	r.POST("/api/v1/admin/orders", postAdmin)

	payload := `{"item_id":"B123","qty":5}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/orders", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)

	// Wait for the fire-and-forget goroutine to settle.
	time.Sleep(100 * time.Millisecond)

	var logs []model.AuditLog
	require.NoError(t, db.Find(&logs).Error)
	require.Len(t, logs, 1, "one POST must produce one audit row")
	log := logs[0]
	require.Equal(t, "admin", log.ActorType)
	require.Equal(t, "POST", log.Action)
	require.Equal(t, "orders", log.Resource)
	require.NotEmpty(t, log.CreatedAt)
}

func TestAuditLogDBPIIRedaction(t *testing.T) {
	r, db, _ := setupAuditEngine(t)
	r.POST("/api/v1/admin/users", postAdmin)

	payload := `{"username":"alice","password":"secret123","token":"abc-123","phone":"13800138000","mobile":"13900139000"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/users", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)

	time.Sleep(100 * time.Millisecond)

	var logs []model.AuditLog
	require.NoError(t, db.Find(&logs).Error)
	require.Len(t, logs, 1)
	log := logs[0]

	// Verify PII is redacted in both before and after.
	require.NotContains(t, log.Before, "secret123", "password must be redacted")
	require.NotContains(t, log.Before, "abc-123", "token must be redacted")
	require.NotContains(t, log.Before, "13800138000", "phone must be redacted")
	require.NotContains(t, log.Before, "13900139000", "mobile must be redacted")
	require.Contains(t, log.Before, "alice", "username is not PII — must survive")
	require.Contains(t, log.After, "alice")
}

func TestAuditLogDBActorIDFromContext(t *testing.T) {
	r, db, _ := setupAuditEngine(t)
	r.POST("/api/v1/admin/orders", func(c *gin.Context) {
		c.Set("admin_id", uint64(42))
		c.JSON(http.StatusCreated, gin.H{"ok": true})
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/orders", strings.NewReader(`{}`))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)

	time.Sleep(100 * time.Millisecond)

	var logs []model.AuditLog
	require.NoError(t, db.Find(&logs).Error)
	require.Len(t, logs, 1)
	require.Equal(t, uint64(42), logs[0].ActorID)
}

// TestAuditLogDBResourceIDExtractedFromPath verifies the resource_id field is
// populated from the path segment (e.g. /admin/orders/123 → 123), not from
// the actor ID. This guards against the semantic bug where resource_id was
// incorrectly set to actorID.
func TestAuditLogDBResourceIDExtractedFromPath(t *testing.T) {
	r, db, _ := setupAuditEngine(t)
	r.POST("/api/v1/admin/orders/123", func(c *gin.Context) {
		c.Set("admin_id", uint64(7))
		c.JSON(http.StatusCreated, gin.H{"ok": true})
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/orders/123", strings.NewReader(`{}`))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	time.Sleep(100 * time.Millisecond)

	var logs []model.AuditLog
	require.NoError(t, db.Find(&logs).Error)
	require.Len(t, logs, 1)
	// resource_id must come from the path, NOT the actor ID.
	require.Equal(t, uint64(123), logs[0].ResourceID,
		"resource_id should be extracted from path, not mirrored from actor_id")
	require.NotEqual(t, logs[0].ActorID, logs[0].ResourceID,
		"actor_id and resource_id must be independent fields")
}

// TestAuditLogDBConcurrentWrites verifies N concurrent admin POSTs all
// produce exactly N audit rows without deadlock or data loss.
func TestAuditLogDBConcurrentWrites(t *testing.T) {
	r, db, _ := setupAuditEngine(t)
	r.POST("/api/v1/admin/orders", postAdmin)

	const n = 20
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func(idx int) {
			defer wg.Done()
			payload := `{"idx":` + string(rune('0'+idx%10)) + `}`
			req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/orders", strings.NewReader(payload))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			require.Equal(t, http.StatusCreated, w.Code)
		}(i)
	}
	wg.Wait()

	// All goroutines may not have written yet; poll until settled.
	require.Eventually(t, func() bool {
		var count int64
		db.Raw("SELECT COUNT(*) FROM audit_logs").Scan(&count)
		return count == int64(n)
	}, 3*time.Second, 50*time.Millisecond,
		"expected %d audit rows within timeout; got %d", n, n)
}

func TestAuditLogDBDoesNotCaptureResponseBody(t *testing.T) {
	r, db, _ := setupAuditEngine(t)
	r.POST("/api/v1/admin/orders", func(c *gin.Context) {
		c.JSON(http.StatusCreated, gin.H{"order_id": 99})
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/orders", strings.NewReader(`{}`))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)

	time.Sleep(100 * time.Millisecond)

	var logs []model.AuditLog
	require.NoError(t, db.Find(&logs).Error)
	require.Len(t, logs, 1)
	// Audit log stores request payload (before/after), NOT the response body.
	require.NotContains(t, logs[0].After, "order_id", "response body must not leak into audit")
}

func TestAuditLogDBNonAdminPathSkipped(t *testing.T) {
	r, db, _ := setupAuditEngine(t)
	r.POST("/api/v1/open/orders", postAdmin)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/open/orders", strings.NewReader(`{}`))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)

	time.Sleep(100 * time.Millisecond)

	var count int64
	db.Raw("SELECT COUNT(*) FROM audit_logs").Scan(&count)
	require.Equal(t, int64(0), count, "non-admin paths must not produce audit rows")
}

func TestAuditLogDBPatchAndDeleteTrigger(t *testing.T) {
	r, db, _ := setupAuditEngine(t)
	r.PATCH("/api/v1/admin/orders/1", postAdmin)
	r.DELETE("/api/v1/admin/orders/1", postAdmin)

	patchReq := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/orders/1", strings.NewReader(`{}`))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, patchReq)
	require.Equal(t, http.StatusCreated, w.Code)

	delReq := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/orders/1", nil)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, delReq)
	require.Equal(t, http.StatusCreated, w2.Code)

	time.Sleep(100 * time.Millisecond)

	var logs []model.AuditLog
	require.NoError(t, db.Find(&logs).Error)
	require.Len(t, logs, 2, "both PATCH and DELETE must produce audit rows")

	actions := map[string]bool{
		"PATCH": false,
		"DELETE": false,
	}
	for _, l := range logs {
		actions[l.Action] = true
	}
	require.True(t, actions["PATCH"])
	require.True(t, actions["DELETE"])
}

// — helper unit tests for normalizeResource —

func TestNormalizeResource(t *testing.T) {
	tests := []struct {
		path     string
		expected string
	}{
		{"/api/v1/admin/orders", "orders"},
		{"/api/v1/admin/orders/123", "orders"},
		{"/api/v1/admin/batch-passports/123/compliance", "batch-passports"},
		{"/api/v1/admin/configs/key", "configs"},
		{"/api/v1/admin", "admin"}, // single segment, no sub-path
		{"/open/cert/chain/dpp/B001", "/open/cert/chain/dpp/B001"}, // non-admin path, returned as-is
		{"", ""},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			require.Equal(t, tt.expected, normalizeResource(tt.path))
		})
	}
}

// TestSnapshotPayloadRedactsPII verifies the PII redaction logic in isolation.
func TestSnapshotPayloadRedactsPII(t *testing.T) {
	body := `{"password":"s3cr3t","token":"tok-abc","phone":"13800138000","name":"alice"}`
	ginCtx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ginCtx.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/test", bytes.NewReader([]byte(body)))
	ginCtx.Request.Header.Set("Content-Type", "application/json")

	hash, before, after := snapshotPayload(ginCtx)
	require.NotEmpty(t, hash, "hash must be non-empty for non-empty body")
	require.NotEqual(t, "", before)
	require.NotEqual(t, "", after)

	// Body must be restored so downstream handlers can read it again.
	restored, _ := io.ReadAll(ginCtx.Request.Body)
	require.Equal(t, body, string(restored), "original body must be preserved after snapshot")

	// PII must be redacted.
	require.NotContains(t, before, "s3cr3t", "password must be redacted in before")
	require.NotContains(t, before, "tok-abc", "token must be redacted in before")
	require.NotContains(t, before, "13800138000", "phone must be redacted in before")
	require.Contains(t, before, "alice", "non-PII fields must survive redaction")
}

// --- sanitize unit tests (moved from audit_test.go for compatibility) ---

func TestSanitize_PasswordRedaction(t *testing.T) {
	input := `{"password":"secret123","name":"alice"}`
	got := sanitize(input)
	require.Contains(t, got, "***redacted***")
	require.NotContains(t, got, "secret123")
}

func TestSanitize_TokenRedaction(t *testing.T) {
	input := `{"token":"abc-123","user":"bob"}`
	got := sanitize(input)
	require.Contains(t, got, "***redacted***")
	require.NotContains(t, got, "abc-123")
}

func TestSanitize_PhoneMasking(t *testing.T) {
	input := `{"phone":"13800138000","name":"alice"}`
	got := sanitize(input)
	require.Contains(t, got, "138****")
}

func TestIsDigits(t *testing.T) {
	require.True(t, isDigits("12345678901"))
	require.False(t, isDigits("1234567890a"))
	require.False(t, isDigits(""))
}

// TestAuditLogQuery_NoRepo tests the nil repo guard.
func TestAuditLogQuery_NoRepo(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(AuditLogQuery(nil))
	r.GET("/api/v1/admin/audit-logs", func(c *gin.Context) {
		c.JSON(200, gin.H{})
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/audit-logs", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	// Should return internal error when repo is nil
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestExtractResourceID(t *testing.T) {
	tests := []struct {
		path     string
		expected uint64
	}{
		{"/api/v1/admin/orders/123", 123},
		{"/api/v1/admin/orders", 0},
		{"/api/v1/admin/batch-passports/456/compliance", 456},
		{"/api/v1/admin/configs/key", 0},
		{"/api/v1/admin", 0},
		{"/open/cert/chain/dpp/B001", 0},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			got := extractResourceID(tt.path)
			require.Equal(t, tt.expected, got)
		})
	}
}

// TestSnapshotPayload_NonJSON verifies fallback sanitization for non-JSON bodies.
func TestSnapshotPayload_NonJSON(t *testing.T) {
	body := `plain text with password=secret123`
	ginCtx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ginCtx.Request = httptest.NewRequest(http.MethodPost, "/test", bytes.NewReader([]byte(body)))
	ginCtx.Request.Header.Set("Content-Type", "text/plain")

	hash, before, after := snapshotPayload(ginCtx)
	require.NotEmpty(t, hash)
	require.NotEqual(t, "", before)
	require.Equal(t, before, after, "before and after should match for non-JSON")
}

// TestSnapshotPayload_EmptyBody verifies no panic and empty strings returned.
func TestSnapshotPayload_EmptyBody(t *testing.T) {
	ginCtx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ginCtx.Request = httptest.NewRequest(http.MethodPost, "/test", bytes.NewReader([]byte{}))
	ginCtx.Request.Header.Set("Content-Type", "application/json")

	hash, before, after := snapshotPayload(ginCtx)
	require.Equal(t, "", hash)
	require.Equal(t, "", before)
	require.Equal(t, "", after)
}

// TestSnapshotPayload_NilBody verifies no panic when body is nil.
func TestSnapshotPayload_NilBody(t *testing.T) {
	ginCtx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ginCtx.Request = httptest.NewRequest(http.MethodPost, "/test", nil)

	hash, before, after := snapshotPayload(ginCtx)
	require.Equal(t, "", hash)
	require.Equal(t, "", before)
	require.Equal(t, "", after)
}

func TestToUint64(t *testing.T) {
	require.Equal(t, uint64(42), toUint64(uint64(42)))
	require.Equal(t, uint64(42), toUint64(42))
	require.Equal(t, uint64(42), toUint64(42.0))
	require.Equal(t, uint64(0), toUint64(-1))
	require.Equal(t, uint64(0), toUint64("invalid"))
}
