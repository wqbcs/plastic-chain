package middleware

import (
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/plastic-chain/backend/pkg/jwt"
	"gorm.io/gorm"
)

// ============================================================================
// JWT helpers
// ============================================================================

func initJWTForTests(t *testing.T) {
	t.Helper()
	secret := "test-secret-key-for-jwt-signing-at-least-32-chars!!"
	if err := jwt.Init(secret); err != nil {
		t.Fatalf("jwt.Init failed: %v", err)
	}
}

func genAdminToken(t *testing.T, role string) string {
	t.Helper()
	token, err := jwt.GenerateAccessToken(42, role)
	if err != nil {
		t.Fatalf("GenerateAccessToken failed: %v", err)
	}
	return token
}

func genUserToken(t *testing.T) string {
	t.Helper()
	token, err := jwt.GenerateAccessToken(99, "user")
	if err != nil {
		t.Fatalf("GenerateAccessToken failed: %v", err)
	}
	return token
}

// ============================================================================
// CORS tests
// ============================================================================

func TestCORSSetsHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(CORS())
	r.GET("/ping", func(c *gin.Context) { c.String(http.StatusOK, "pong") })

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set("Origin", "https://admin.plastic-chain.local")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	h := w.Result().Header
	if got := h.Get("Access-Control-Allow-Origin"); got != "https://admin.plastic-chain.local" {
		t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, "https://admin.plastic-chain.local")
	}
	if got := h.Get("Access-Control-Allow-Methods"); got != "GET, POST, PUT, DELETE, OPTIONS" {
		t.Errorf("Allow-Methods = %q", got)
	}
	if got := h.Get("Access-Control-Allow-Headers"); got != "Authorization, Content-Type, X-Requested-With" {
		t.Errorf("Allow-Headers = %q", got)
	}
	if got := h.Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Errorf("Allow-Credentials = %q, want true", got)
	}
}

func TestCORSRejectsUnlistedOrigin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(CORS())
	r.GET("/ping", func(c *gin.Context) { c.String(http.StatusOK, "pong") })

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set("Origin", "https://evil.example.com")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if got := w.Result().Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("Access-Control-Allow-Origin = %q, want empty for disallowed origin", got)
	}
}

func TestCORSEmptyOriginAllowed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(CORS())
	r.GET("/ping", func(c *gin.Context) { c.String(http.StatusOK, "pong") })

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	// Empty origin should be allowed (same-origin request).
	if got := w.Result().Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("Access-Control-Allow-Origin = %q, want empty for blank origin", got)
	}
}

func TestCORSOptionsPreflight(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(CORS())
	r.GET("/ping", func(c *gin.Context) { c.String(http.StatusOK, "pong") })

	req := httptest.NewRequest(http.MethodOptions, "/ping", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNoContent {
		t.Fatalf("OPTIONS preflight status = %d, want %d", w.Code, http.StatusNoContent)
	}
}

// CORS_ALLOWED_ORIGINS 让换端口不用改代码：白名单写死时，vite 换到 8113，
// 浏览器里所有接口都会静默失败（后端连 Allow-Origin 都不返回，真实原因被浏览器藏起来）。
// 这条测试钉住「环境变量里的 origin 能过」，并确保默认白名单仍然有效。
func TestCORSHonorsEnvOrigins(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", " http://localhost:8113 , ,https://admin.plastic-chain.local ")

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(CORS())
	r.GET("/ping", func(c *gin.Context) { c.String(http.StatusOK, "pong") })

	for _, origin := range []string{"http://localhost:8113", "https://admin.plastic-chain.local"} {
		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		req.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if got := w.Result().Header.Get("Access-Control-Allow-Origin"); got != origin {
			t.Errorf("origin %q: Allow-Origin = %q, want %q", origin, got, origin)
		}
	}

	// 未列入的 origin 仍然被拒（环境变量不是「放开一切」的开关）
	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set("Origin", "https://evil.example.com")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if got := w.Result().Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("evil origin: Allow-Origin = %q, want empty", got)
	}
}

// 空白/逗号噪声不该被当成合法 origin 塞进白名单。
func TestCORSAllowedOriginsSkipsBlank(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", " , ,  ")
	got := corsAllowedOrigins()
	if len(got) != len(defaultCORSOrigins) {
		t.Fatalf("len = %d, want %d（空值应被忽略）", len(got), len(defaultCORSOrigins))
	}
	for _, o := range got {
		if o != strings.TrimSpace(o) || o == "" {
			t.Errorf("白名单里出现了未清洗的 origin %q", o)
		}
	}
}

// ============================================================================
// Logger tests
// ============================================================================

func TestLoggerCategorizesStatus(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(Logger())
	r.GET("/ok", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	r.GET("/err", func(c *gin.Context) { c.String(http.StatusBadRequest, "err") })
	r.GET("/srv", func(c *gin.Context) { c.String(http.StatusInternalServerError, "srv") })

	var captured []string
	oldSink := testLoggerSink
	testLoggerSink = func(line string) { captured = append(captured, line) }
	defer func() { testLoggerSink = oldSink }()

	for _, path := range []string{"/ok", "/err", "/srv"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		wr := httptest.NewRecorder()
		r.ServeHTTP(wr, req)
	}
	if len(captured) != 3 {
		t.Fatalf("expected 3 log lines, got %d: %v", len(captured), captured)
	}
	var logs []map[string]any
	for _, line := range captured {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("invalid JSON log line %q: %v", line, err)
		}
		logs = append(logs, m)
	}
	checkLevel := func(idx int, want string) {
		got, _ := logs[idx]["level"].(string)
		if got != want {
			t.Errorf("log[%d] level = %q, want %q (full: %s)", idx, got, want, captured[idx])
		}
	}
	checkLevel(0, "info")  // 200
	checkLevel(1, "warn")  // 400
	checkLevel(2, "error") // 500
}

func TestLoggerPreservesPathAndStatus(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(Logger())
	r.GET("/foo/bar", func(c *gin.Context) { c.String(201, "created") })

	var captured []string
	oldSink := testLoggerSink
	testLoggerSink = func(line string) { captured = append(captured, line) }
	defer func() { testLoggerSink = oldSink }()

	req := httptest.NewRequest(http.MethodGet, "/foo/bar", nil)
	wr := httptest.NewRecorder()
	r.ServeHTTP(wr, req)

	if len(captured) != 1 {
		t.Fatalf("expected 1 log line, got %d: %v", len(captured), captured)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(captured[0]), &m); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if got := m["path"]; got != "/foo/bar" {
		t.Errorf("path = %v, want /foo/bar", got)
	}
	if int(m["status"].(float64)) != 201 {
		t.Errorf("status = %v, want 201", int(m["status"].(float64)))
	}
	if _, ok := m["latency_ms"]; !ok {
		t.Error("latency_ms missing from log")
	}
}

// ============================================================================
// AuthRequired tests
// ============================================================================

func TestAuthRequiredMissingHeader(t *testing.T) {
	initJWTForTests(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(AuthRequired())
	r.GET("/protected", func(c *gin.Context) { c.JSON(200, gin.H{"ok": true}) })

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
	var body map[string]any
	json.Unmarshal(w.Body.Bytes(), &body)
	if int(body["code"].(float64)) != errcode.MissingToken {
		t.Errorf("code = %v, want %d", body["code"], errcode.MissingToken)
	}
}

func TestAuthRequiredInvalidFormat(t *testing.T) {
	initJWTForTests(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(AuthRequired())
	r.GET("/protected", func(c *gin.Context) { c.JSON(200, gin.H{"ok": true}) })

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "InvalidFormat abc123")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
	var body map[string]any
	json.Unmarshal(w.Body.Bytes(), &body)
	// When the header doesn't start with "Bearer ", TrimPrefix is a no-op,
	// so tokenStr == authHeader and we fall into the "invalid format" branch
	// which returns code 2001.
	if int(body["code"].(float64)) != errcode.MissingToken {
		t.Errorf("code = %v, want %d", body["code"], errcode.MissingToken)
	}
}

func TestAuthRequiredValidTokenSetsContext(t *testing.T) {
	initJWTForTests(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(AuthRequired())
	var capturedUserID, capturedRole any
	r.GET("/protected", func(c *gin.Context) {
		capturedUserID, _ = c.Get("user_id")
		capturedRole, _ = c.Get("role")
		c.JSON(200, gin.H{"ok": true})
	})

	token := genAdminToken(t, "admin")
	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if capturedUserID != uint64(42) {
		t.Errorf("user_id = %v, want 42", capturedUserID)
	}
	if capturedRole != "admin" {
		t.Errorf("role = %v, want admin", capturedRole)
	}
}

func TestAuthRequiredInvalidToken(t *testing.T) {
	initJWTForTests(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(AuthRequired())
	r.GET("/protected", func(c *gin.Context) { c.JSON(200, gin.H{"ok": true}) })

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer not-a-real-token")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
	var body map[string]any
	json.Unmarshal(w.Body.Bytes(), &body)
	if int(body["code"].(float64)) != errcode.TokenExpired {
		t.Errorf("code = %v, want %d", body["code"], errcode.TokenExpired)
	}
}

func TestAuthRequiredBearerPrefixOnly(t *testing.T) {
	initJWTForTests(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(AuthRequired())
	r.GET("/protected", func(c *gin.Context) { c.JSON(200, gin.H{"ok": true}) })

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}

func TestAuthRequiredRejectsRefreshToken(t *testing.T) {
	initJWTForTests(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(AuthRequired())
	r.GET("/protected", func(c *gin.Context) { c.JSON(200, gin.H{"ok": true}) })

	rt, err := jwt.GenerateRefreshToken(1, "user")
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+rt)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}

// ============================================================================
// AdminAuth tests
// ============================================================================

func TestAdminAuthRejectsRegularUser(t *testing.T) {
	initJWTForTests(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(AdminAuth())
	r.GET("/admin/secret", func(c *gin.Context) { c.JSON(200, gin.H{"ok": true}) })

	token := genUserToken(t)
	req := httptest.NewRequest(http.MethodGet, "/admin/secret", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", w.Code)
	}
	var body map[string]any
	json.Unmarshal(w.Body.Bytes(), &body)
	if int(body["code"].(float64)) != 3001 {
		t.Errorf("code = %v, want 3001 (NotAdmin=3002 is unused in AdminAuth)", body["code"])
	}
}

func TestAdminAuthAcceptsAdminRole(t *testing.T) {
	initJWTForTests(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(AdminAuth())
	var capturedRole any
	r.GET("/admin/secret", func(c *gin.Context) {
		capturedRole, _ = c.Get("role")
		c.JSON(200, gin.H{"ok": true})
	})

	token := genAdminToken(t, "admin")
	req := httptest.NewRequest(http.MethodGet, "/admin/secret", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if capturedRole != "admin" {
		t.Errorf("role = %v, want admin", capturedRole)
	}
}

func TestAdminAuthAcceptsSuperAdminRole(t *testing.T) {
	initJWTForTests(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(AdminAuth())
	var capturedAdminID any
	r.GET("/admin/secret", func(c *gin.Context) {
		capturedAdminID, _ = c.Get("admin_id")
		c.JSON(200, gin.H{"ok": true})
	})

	token := genAdminToken(t, "super_admin")
	req := httptest.NewRequest(http.MethodGet, "/admin/secret", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if capturedAdminID != uint64(42) {
		t.Errorf("admin_id = %v, want 42", capturedAdminID)
	}
}

func TestAdminAuthMissingHeader(t *testing.T) {
	initJWTForTests(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(AdminAuth())
	r.GET("/admin/secret", func(c *gin.Context) { c.JSON(200, gin.H{"ok": true}) })

	req := httptest.NewRequest(http.MethodGet, "/admin/secret", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}

// ============================================================================
// MAdminAuth tests
// ============================================================================

func TestMAdminAuthAcceptsManager(t *testing.T) {
	initJWTForTests(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(MAdminAuth())
	var captured any
	r.GET("/m/secret", func(c *gin.Context) {
		captured, _ = c.Get("m_role")
		c.JSON(200, gin.H{"ok": true})
	})

	token, err := jwt.GenerateAccessToken(7, "manager")
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/m/secret", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if captured != "manager" {
		t.Errorf("m_role = %v, want manager", captured)
	}
}

func TestMAdminAuthAcceptsRecycler(t *testing.T) {
	initJWTForTests(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(MAdminAuth())
	r.GET("/m/secret", func(c *gin.Context) { c.JSON(200, gin.H{"ok": true}) })

	token, err := jwt.GenerateAccessToken(8, "recycler")
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/m/secret", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
}

func TestMAdminAuthRejectsAdmin(t *testing.T) {
	initJWTForTests(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(MAdminAuth())
	r.GET("/m/secret", func(c *gin.Context) { c.JSON(200, gin.H{"ok": true}) })

	token := genAdminToken(t, "admin")
	req := httptest.NewRequest(http.MethodGet, "/m/secret", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", w.Code)
	}
	var body map[string]any
	json.Unmarshal(w.Body.Bytes(), &body)
	if int(body["code"].(float64)) != errcode.ManagerScopeLimit {
		t.Errorf("code = %v, want %d", body["code"], errcode.ManagerScopeLimit)
	}
}

func TestMAdminAuthRejectsUser(t *testing.T) {
	initJWTForTests(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(MAdminAuth())
	r.GET("/m/secret", func(c *gin.Context) { c.JSON(200, gin.H{"ok": true}) })

	token := genUserToken(t)
	req := httptest.NewRequest(http.MethodGet, "/m/secret", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", w.Code)
	}
}

func TestMAdminAuthMissingHeader(t *testing.T) {
	initJWTForTests(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(MAdminAuth())
	r.GET("/m/secret", func(c *gin.Context) { c.JSON(200, gin.H{"ok": true}) })

	req := httptest.NewRequest(http.MethodGet, "/m/secret", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}

// ============================================================================
// ShareTokenAuth tests
// ============================================================================

func setupShareTokenEngine(t *testing.T) (*service.ShareTokenService, *gin.Engine) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open in-memory DB: %v", err)
	}
	if err := db.AutoMigrate(&model.ShareToken{}); err != nil {
		t.Fatalf("AutoMigrate: %v", err)
	}
	repo := repository.NewShareTokenRepository(db)
	svc := service.NewShareTokenService(repo)
	r := gin.New()
	r.Use(ShareTokenAuth(svc))
	return svc, r
}

func TestShareTokenAuthMissingHeader(t *testing.T) {
	svc, r := setupShareTokenEngine(t)
	_ = svc
	req := httptest.NewRequest(http.MethodGet, "/carbon/data", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
	var body map[string]any
	json.Unmarshal(w.Body.Bytes(), &body)
	if int(body["code"].(float64)) != errcode.ShareTokenInvalid {
		t.Errorf("code = %v, want %d", body["code"], errcode.ShareTokenInvalid)
	}
}

func TestShareTokenAuthMissingBearerPrefix(t *testing.T) {
	svc, r := setupShareTokenEngine(t)
	_ = svc
	req := httptest.NewRequest(http.MethodGet, "/carbon/data", nil)
	req.Header.Set("Authorization", "rawtoken123")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}

func TestShareTokenAuthValidToken(t *testing.T) {
	svc, r := setupShareTokenEngine(t)
	var capturedUID any
	r.GET("/carbon/data", func(c *gin.Context) {
		capturedUID, _ = c.Get("share_user_id")
		c.JSON(http.StatusOK, gin.H{"carbon_kg": 50.0})
	})

	tokenObj, err := svc.Generate(123, "carbon:user:123", 3600)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/carbon/data", nil)
	req.Header.Set("Authorization", "Bearer "+tokenObj.Token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}
	if capturedUID != uint64(123) {
		t.Errorf("share_user_id = %v, want 123", capturedUID)
	}
}

// URL 里的令牌就是凭证：分享出去的链接在浏览器里打开时不会带 Authorization 头，
// 只认 header 的中间件会让「扫码查看」永远 401。这条用例锁住新语义。
func TestShareTokenAuthAcceptsTokenFromPath(t *testing.T) {
	svc, r := setupShareTokenEngine(t)
	var capturedUID any
	r.GET("/share/carbon/:token", func(c *gin.Context) {
		capturedUID, _ = c.Get("share_user_id")
		c.JSON(http.StatusOK, gin.H{"carbon_kg": 12.5})
	})

	tokenObj, err := svc.Generate(456, "carbon:read", 3600)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/share/carbon/"+tokenObj.Token, nil)
	// 故意不带 Authorization：模拟扫码人的浏览器
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}
	if capturedUID != uint64(456) {
		t.Errorf("share_user_id = %v, want 456", capturedUID)
	}
}

// 路径里的令牌无效时必须 401，且不能因为「有路径参数」就跳过校验。
func TestShareTokenAuthRejectsInvalidPathToken(t *testing.T) {
	_, r := setupShareTokenEngine(t)
	r.GET("/share/carbon/:token", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"carbon_kg": 12.5})
	})
	req := httptest.NewRequest(http.MethodGet, "/share/carbon/deadbeef", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}

func TestShareTokenAuthInvalidToken(t *testing.T) {
	svc, r := setupShareTokenEngine(t)
	_ = svc
	req := httptest.NewRequest(http.MethodGet, "/carbon/data", nil)
	req.Header.Set("Authorization", "Bearer fake-token")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}

func TestShareTokenAuthTokenConsumedOnce(t *testing.T) {
	// The ShareTokenAuth middleware only verifies; consumption happens in
	// the handler. This test verifies the middleware correctly rejects an
	// already-consumed token (simulated by updating the DB directly).
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open DB: %v", err)
	}
	if err := db.AutoMigrate(&model.ShareToken{}); err != nil {
		t.Fatalf("AutoMigrate: %v", err)
	}
	repo := repository.NewShareTokenRepository(db)
	svc := service.NewShareTokenService(repo)

	r := gin.New()
	r.Use(ShareTokenAuth(svc))
	r.GET("/carbon/data", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{}) })

	tokenObj, err := svc.Generate(456, "carbon:user:456", 3600)
	if err != nil {
		t.Fatal(err)
	}

	// Simulate consumption by marking consumed_at directly in DB.
	db.Exec("UPDATE share_tokens SET consumed_at = ? WHERE token = ?",
		"2026-01-01 00:00:00", tokenObj.Token)

	req := httptest.NewRequest(http.MethodGet, "/carbon/data", nil)
	req.Header.Set("Authorization", "Bearer "+tokenObj.Token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("consumed token status = %d, want 401", w.Code)
	}
}

func TestShareTokenAuthTokenExpired(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open DB: %v", err)
	}
	if err := db.AutoMigrate(&model.ShareToken{}); err != nil {
		t.Fatalf("AutoMigrate: %v", err)
	}
	repo := repository.NewShareTokenRepository(db)
	svc := service.NewShareTokenService(repo)

	tokenObj, err := svc.Generate(789, "carbon:user:789", 0)
	if err != nil {
		t.Fatal(err)
	}
	// Backdate created_at to ensure the token is definitely expired.
	db.Exec("UPDATE share_tokens SET created_at = '2020-01-01 00:00:00' WHERE token = ?",
		tokenObj.Token)

	r := gin.New()
	r.Use(ShareTokenAuth(svc))
	r.GET("/carbon/data", func(c *gin.Context) { c.JSON(200, gin.H{}) })

	req := httptest.NewRequest(http.MethodGet, "/carbon/data", nil)
	req.Header.Set("Authorization", "Bearer "+tokenObj.Token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expired token status = %d, want 401", w.Code)
	}
}

// ============================================================================
// TraceID tests
// ============================================================================

func TestTraceIDGeneratesID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(TraceID())
	var captured string
	r.GET("/ping", func(c *gin.Context) {
		captured = GetTraceID(c)
		c.String(http.StatusOK, "ok")
	})

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if captured == "" {
		t.Fatal("trace_id is empty")
	}
	if len(captured) != 32 {
		t.Errorf("trace_id length = %d, want 32 hex chars", len(captured))
	}
}

func TestTraceIDReusesClientProvided(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(TraceID())
	var captured string
	r.GET("/ping", func(c *gin.Context) {
		captured = GetTraceID(c)
		c.String(http.StatusOK, "ok")
	})

	clientID := "abc123def456ghi789jkl012mno345pq"
	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set(TraceIDHeader, clientID)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if captured != clientID {
		t.Errorf("trace_id = %q, want %q", captured, clientID)
	}
}

func TestTraceIDEmptyClientHeaderGenerates(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(TraceID())
	var captured string
	r.GET("/ping", func(c *gin.Context) {
		captured = GetTraceID(c)
		c.String(http.StatusOK, "ok")
	})

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set(TraceIDHeader, "")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if captured == "" {
		t.Fatal("trace_id is empty after empty client header")
	}
}

// ============================================================================
// StructuredLogger tests
// ============================================================================

func TestStructuredLoggerOutputsJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(StructuredLogger())
	r.GET("/ping", func(c *gin.Context) { c.String(http.StatusOK, "pong") })

	var captured []string
	oldSink := testStructuredLoggerSink
	testStructuredLoggerSink = func(line string) { captured = append(captured, line) }
	defer func() { testStructuredLoggerSink = oldSink }()

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	wr := httptest.NewRecorder()
	r.ServeHTTP(wr, req)

	if len(captured) != 1 {
		t.Fatalf("expected 1 log line, got %d: %v", len(captured), captured)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(captured[0]), &m); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if m["path"] != "/ping" {
		t.Errorf("path = %v, want /ping", m["path"])
	}
	if int(m["status"].(float64)) != 200 {
		t.Errorf("status = %v, want 200", m["status"])
	}
	if m["level"] != "info" {
		t.Errorf("level = %v, want info", m["level"])
	}
	if m["method"] != "GET" {
		t.Errorf("method = %v, want GET", m["method"])
	}
}

func TestStructuredLoggerErrorsOn500(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(StructuredLogger())
	r.GET("/fail", func(c *gin.Context) { c.String(http.StatusInternalServerError, "boom") })

	var captured []string
	oldSink := testStructuredLoggerSink
	testStructuredLoggerSink = func(line string) { captured = append(captured, line) }
	defer func() { testStructuredLoggerSink = oldSink }()

	req := httptest.NewRequest(http.MethodGet, "/fail", nil)
	wr := httptest.NewRecorder()
	r.ServeHTTP(wr, req)

	if len(captured) != 1 {
		t.Fatalf("expected 1 log line, got %d: %v", len(captured), captured)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(captured[0]), &m); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if m["level"] != "error" {
		t.Errorf("level = %v, want error for 500", m["level"])
	}
}

func TestStructuredLoggerWarnsOn400(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(StructuredLogger())
	r.GET("/bad", func(c *gin.Context) { c.String(http.StatusBadRequest, "bad") })

	var captured []string
	oldSink := testStructuredLoggerSink
	testStructuredLoggerSink = func(line string) { captured = append(captured, line) }
	defer func() { testStructuredLoggerSink = oldSink }()

	req := httptest.NewRequest(http.MethodGet, "/bad", nil)
	wr := httptest.NewRecorder()
	r.ServeHTTP(wr, req)

	if len(captured) != 1 {
		t.Fatalf("expected 1 log line, got %d: %v", len(captured), captured)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(captured[0]), &m); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if m["level"] != "warn" {
		t.Errorf("level = %v, want warn for 400", m["level"])
	}
}

// ============================================================================
// formatUserID / formatJSON unit tests
// ============================================================================

func TestFormatUserID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set("user_id", uint64(42))
	if got := formatUserID(c); got != "42" {
		t.Errorf("formatUserID = %q, want 42", got)
	}
	c2, _ := gin.CreateTestContext(httptest.NewRecorder())
	if got := formatUserID(c2); got != "" {
		t.Errorf("absent user_id = %q, want empty", got)
	}
}

func TestFormatJSONRoundTrip(t *testing.T) {
	entry := LogEntry{
		Level:    "info",
		Path:     "/ping",
		Method:   "GET",
		Status:   200,
		Latency:  5,
		UserID:   "42",
		ClientIP: "127.0.0.1",
	}
	out := formatJSON(entry)
	var got LogEntry
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if got.Level != "info" {
		t.Errorf("level = %q", got.Level)
	}
	// formatJSON does NOT include user_id (omitempty field not emitted when empty string).
	// Verify the fields that ARE present.
	if got.Path != "/ping" {
		t.Errorf("path = %q", got.Path)
	}
	if got.Method != "GET" {
		t.Errorf("method = %q", got.Method)
	}
	if got.Status != 200 {
		t.Errorf("status = %d", got.Status)
	}
}

// ============================================================================
// SecurityHeaders – HSTS only over TLS
// ============================================================================

func TestHSTSMissingOnPlainHTTP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(SecurityHeaders())
	r.GET("/ping", func(c *gin.Context) { c.String(http.StatusOK, "pong") })

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if got := w.Result().Header.Get("Strict-Transport-Security"); got != "" {
		t.Errorf("HSTS should not be set on plain HTTP, got %q", got)
	}
}

func TestHSTSSetOnTLS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(SecurityHeaders())
	r.GET("/ping", func(c *gin.Context) { c.String(http.StatusOK, "pong") })

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.TLS = &tls.ConnectionState{}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if got := w.Result().Header.Get("Strict-Transport-Security"); got == "" {
		t.Error("HSTS should be set when TLS is present")
	}
}
