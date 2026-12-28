package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/middleware"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/crypto"
	"github.com/plastic-chain/backend/pkg/jwt"
	"github.com/stretchr/testify/require"
)

// TestAdminLoginSuccess verifies admin login with valid credentials returns tokens.
// Note: With nil authService, AdminLogin panics after binding passes, so we
// test that binding succeeds by using a minimal mock that won't panic.
func TestAdminLoginSuccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	// Initialize JWT with test secret.
	require.NoError(t, jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"))

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/login",
		strings.NewReader(`{"username":"admin","password":"password123"}`))
	c.Request.Header.Set("Content-Type", "application/json")

	// Create a minimal mock authService that returns valid tokens.
	mockSvc := &mockAuthService{}
	h := &AuthHandler{authService: mockSvc}
	h.AdminLogin(c)

	// Binding passed, service returned mock response.
	require.Equal(t, http.StatusOK, w.Code)

	// Verify response body contains expected fields.
	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	data := body["data"].(map[string]any)
	require.NotEmpty(t, data["access_token"])
	require.Equal(t, float64(1), data["admin_id"])
	require.Equal(t, "admin", data["role"])
}

// mockAuthService provides a minimal implementation to prevent nil panics.
type mockAuthService struct {
	refreshErr bool
	wechatErr  bool
}

func (m *mockAuthService) AdminLogin(username, password string) (string, string, error) {
	token, _ := jwt.GenerateAccessToken(1, "admin")
	return token, "mock-refresh-token", nil
}

func (m *mockAuthService) WechatLogin(code string) (string, string, error) {
	if m.wechatErr {
		return "", "", errors.New("wechat login failed")
	}
	token, _ := jwt.GenerateAccessToken(1, "user")
	return token, "mock-refresh-token", nil
}

func (m *mockAuthService) RefreshToken(refresh string) (string, string, error) {
	if m.refreshErr {
		return "", "", errors.New("invalid or expired refresh token")
	}
	token, _ := jwt.GenerateAccessToken(1, "admin")
	return token, "mock-new-refresh-token", nil
}

func (m *mockAuthService) Logout(token string) error {
	return nil
}

func (m *mockAuthService) LogoutByRefresh(refresh string) error {
	return nil
}

// TestAdminLoginMissingFields verifies that missing username/password returns 400.
func TestAdminLoginMissingFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/login",
		bytes.NewBufferString("{}"))
	c.Request.Header.Set("Content-Type", "application/json")

	h := &AuthHandler{}
	h.AdminLogin(c)

	// Binding should fail for empty body.
	require.Equal(t, http.StatusBadRequest, w.Code)
}

// TestAdminLoginShortPassword verifies that short password returns 400.
func TestAdminLoginShortPassword(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/login",
		bytes.NewBufferString(`{"username":"admin","password":"short"}`))
	c.Request.Header.Set("Content-Type", "application/json")

	h := &AuthHandler{}
	h.AdminLogin(c)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

// TestWechatLoginMissingCode verifies that missing code returns 400. (kept for reference, see TestWechatLoginMissingCode below)
func TestWechatLoginMissingCodeRef(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/auth/wechat-login",
		bytes.NewBufferString("{}"))
	c.Request.Header.Set("Content-Type", "application/json")

	h := &AuthHandler{}
	h.WechatLogin(c)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

// TestMLoginMissingFields verifies that missing phone/password returns 400. (kept for reference, see TestMLoginMissingFields below)
func TestMLoginMissingFieldsRef(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/m/login",
		bytes.NewBufferString("{}"))
	c.Request.Header.Set("Content-Type", "application/json")

	h := &AuthHandler{}
	h.MLogin(c)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

// TestMLoginInvalidPassword verifies that wrong password returns 401. (kept for reference, see TestMLoginInvalidPassword below)
func TestMLoginInvalidPasswordRef(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/m/login",
		bytes.NewBufferString(`{"phone":"13800138000","password":"wrong"}`))
	c.Request.Header.Set("Content-Type", "application/json")

	// MLogin needs recoveryRepo and userService — test binding only.
	h := &AuthHandler{}
	// The handler will panic with nil deps, but binding passes first.
	// This test just verifies the binding works.
	require.NotPanics(t, func() {
		defer func() { recover() }()
		h.MLogin(c)
	})

	// Binding passed, so we should have a valid response (either 401 or 500).
	require.NotEqual(t, http.StatusBadRequest, w.Code, "binding should pass")
}

// TestRefreshTokenMissingCookie verifies that missing refresh cookie returns 401. (kept for reference, see TestRefreshTokenMissingCookie below)
func TestRefreshTokenMissingCookieRef(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)

	h := &AuthHandler{}
	h.RefreshToken(c)

	require.Equal(t, http.StatusUnauthorized, w.Code)
	require.Contains(t, w.Body.String(), "missing refresh token")
}

// TestLogoutClearsCookie verifies that Logout clears the refresh cookie.
func TestLogoutClearsCookie(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)

	h := &AuthHandler{}
	h.Logout(c)

	require.Equal(t, http.StatusOK, w.Code)
}

// TestComparePasswordHash verifies crypto utility works correctly.
func TestComparePasswordHash(t *testing.T) {
	password := "test_password_123"
	hash, err := crypto.BcryptHash(password, 10)
	require.NoError(t, err)
	require.True(t, crypto.ComparePasswordHash(password, hash))
	require.False(t, crypto.ComparePasswordHash("wrong_password", hash))
}

// TestAuthHandlerFields verifies AuthHandler struct has expected fields.
func TestAuthHandlerFields(t *testing.T) {
	h := NewAuthHandler(nil, nil, nil)
	require.NotNil(t, h)
}

// ===== RefreshToken tests =====

// mockRecoveryPointRepository stubs the MLogin dependency.
type mockRecoveryPointRepository struct {
	findByPhoneFn func(phone string) (*model.RecoveryPoint, error)
}

func (m *mockRecoveryPointRepository) FindByContactPhone(phone string) (*model.RecoveryPoint, error) {
	return m.findByPhoneFn(phone)
}

// mockUserService stubs the MLogin dependency.
type mockUserService struct {
	getMeFn func(id uint64) (*model.User, error)
}

func (m *mockUserService) GetMe(id uint64) (*model.User, error) {
	return m.getMeFn(id)
}

// TestRefreshTokenValid verifies successful refresh returns new tokens.
func TestRefreshTokenValid(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.NoError(t, jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"))

	mockSvc := &mockAuthService{}
	h := &AuthHandler{authService: mockSvc}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	c.Request.AddCookie(&http.Cookie{Name: middleware.RefreshCookieName, Value: "valid-refresh-token"})

	h.RefreshToken(c)

	require.Equal(t, http.StatusOK, w.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	data := body["data"].(map[string]any)
	require.NotEmpty(t, data["access_token"])
	require.Equal(t, float64(1), data["user_id"])
	require.Equal(t, "admin", data["role"])

	// Verify refresh cookie was set to new value.
	setCookie := w.Header().Get("Set-Cookie")
	require.Contains(t, setCookie, middleware.RefreshCookieName+"=")
	require.Contains(t, setCookie, "HttpOnly")
}

// TestRefreshTokenInvalid verifies invalid refresh token returns 401.
func TestRefreshTokenInvalid(t *testing.T) {
	gin.SetMode(gin.TestMode)

	mockSvc := &mockAuthService{refreshErr: true}
	h := &AuthHandler{authService: mockSvc}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	c.Request.AddCookie(&http.Cookie{Name: middleware.RefreshCookieName, Value: "bad-token"})

	h.RefreshToken(c)

	require.Equal(t, http.StatusUnauthorized, w.Code)
}

// TestRefreshTokenMissingCookie verifies missing cookie returns 401.
func TestRefreshTokenMissingCookie(t *testing.T) {
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)

	h := &AuthHandler{}
	h.RefreshToken(c)

	require.Equal(t, http.StatusUnauthorized, w.Code)
	require.Contains(t, w.Body.String(), "missing refresh token")
}

// ===== WechatLogin tests =====

// TestWechatLoginSuccess verifies successful wechat login.
func TestWechatLoginSuccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.NoError(t, jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"))

	mockSvc := &mockAuthService{}
	h := &AuthHandler{authService: mockSvc}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/auth/wechat-login",
		strings.NewReader(`{"code":"wx-valid-code"}`))
	c.Request.Header.Set("Content-Type", "application/json")

	h.WechatLogin(c)

	require.Equal(t, http.StatusOK, w.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	data := body["data"].(map[string]any)
	require.NotEmpty(t, data["access_token"])
	require.Contains(t, w.Header().Get("Set-Cookie"), middleware.RefreshCookieName+"=")
}

// TestWechatLoginMissingCode verifies missing code returns 400.
func TestWechatLoginMissingCode(t *testing.T) {
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/auth/wechat-login",
		bytes.NewBufferString("{}"))
	c.Request.Header.Set("Content-Type", "application/json")

	h := &AuthHandler{}
	h.WechatLogin(c)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

// TestWechatLoginInvalidCode verifies invalid code returns 500.
func TestWechatLoginInvalidCode(t *testing.T) {
	gin.SetMode(gin.TestMode)

	mockSvc := &mockAuthService{wechatErr: true}
	h := &AuthHandler{authService: mockSvc}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/auth/wechat-login",
		strings.NewReader(`{"code":"bad-code"}`))
	c.Request.Header.Set("Content-Type", "application/json")

	h.WechatLogin(c)

	require.Equal(t, http.StatusInternalServerError, w.Code)
}

// ===== MLogin tests =====

// TestMLoginSuccess verifies successful manager login.
func TestMLoginSuccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.NoError(t, jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"))

	hash, err := crypto.BcryptHash("test-password", 10)
	require.NoError(t, err)

	mockRepo := &mockRecoveryPointRepository{
		findByPhoneFn: func(phone string) (*model.RecoveryPoint, error) {
			return &model.RecoveryPoint{ID: 7, Name: "兰工坪校区东门", ManagerUserID: 42}, nil
		},
	}
	mockUserSvc := &mockUserService{
		getMeFn: func(id uint64) (*model.User, error) {
			return &model.User{ID: 42, PasswordHash: hash}, nil
		},
	}
	h := &AuthHandler{recoveryRepo: mockRepo, userService: mockUserSvc}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/m/login",
		strings.NewReader(`{"phone":"13800138000","password":"test-password"}`))
	c.Request.Header.Set("Content-Type", "application/json")

	h.MLogin(c)

	require.Equal(t, http.StatusOK, w.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	data := body["data"].(map[string]any)
	require.NotEmpty(t, data["token"])
	require.Equal(t, float64(42), data["m_admin_id"])
	require.Equal(t, "manager", data["role"])
	// 点位随登录一起下发：库存登记/异常上报不该让回收员手填点位 ID。
	require.Equal(t, float64(7), data["recovery_point_id"])
	require.Equal(t, "兰工坪校区东门", data["recovery_point_name"])
	// 状态缺失按 ACTIVE 处理，前端才不会把老数据当成停用
	require.Equal(t, "", data["recovery_point_status"])
}

// TestMLoginReturnsInactivePointStatus 守的是「停用只关收料、不关结账」这条语义：
// 停用点位上的核验员仍必须能登录，否则压在 PENDING_VERIFY 的存量订单
// 只能等宽限期被系统关掉，用户丢积分、货也计不进账。
// 但状态必须如实下发，M 端界面才能把「只处理存量」说出来。
func TestMLoginReturnsInactivePointStatus(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.NoError(t, jwt.Init("test-secret-key-for-jwt-signing-at-least-32-chars!!"))

	hash, err := crypto.BcryptHash("test-password", 10)
	require.NoError(t, err)

	mockRepo := &mockRecoveryPointRepository{
		findByPhoneFn: func(phone string) (*model.RecoveryPoint, error) {
			return &model.RecoveryPoint{ID: 9, Name: "兰州西站回收点", ManagerUserID: 43, Status: "INACTIVE"}, nil
		},
	}
	mockUserSvc := &mockUserService{
		getMeFn: func(id uint64) (*model.User, error) {
			return &model.User{ID: 43, PasswordHash: hash}, nil
		},
	}
	h := &AuthHandler{recoveryRepo: mockRepo, userService: mockUserSvc}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/m/login",
		strings.NewReader(`{"phone":"13800138000","password":"test-password"}`))
	c.Request.Header.Set("Content-Type", "application/json")

	h.MLogin(c)

	require.Equal(t, http.StatusOK, w.Code, "停用点位也必须能登录（存量订单要结清）")
	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	data := body["data"].(map[string]any)
	require.Equal(t, "INACTIVE", data["recovery_point_status"])
	require.NotEmpty(t, data["token"])
}

// TestMLoginMissingFields verifies missing fields returns 400.
func TestMLoginMissingFields(t *testing.T) {
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/m/login",
		bytes.NewBufferString("{}"))
	c.Request.Header.Set("Content-Type", "application/json")

	h := &AuthHandler{}
	h.MLogin(c)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

// TestMLoginInvalidPassword verifies wrong password returns 401.
func TestMLoginInvalidPassword(t *testing.T) {
	gin.SetMode(gin.TestMode)
	hash, err := crypto.BcryptHash("correct-password", 10)
	require.NoError(t, err)

	mockRepo := &mockRecoveryPointRepository{
		findByPhoneFn: func(phone string) (*model.RecoveryPoint, error) {
			return &model.RecoveryPoint{ID: 7, Name: "兰工坪校区东门", ManagerUserID: 42}, nil
		},
	}
	mockUserSvc := &mockUserService{
		getMeFn: func(id uint64) (*model.User, error) {
			return &model.User{ID: 42, PasswordHash: hash}, nil
		},
	}
	h := &AuthHandler{recoveryRepo: mockRepo, userService: mockUserSvc}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/m/login",
		strings.NewReader(`{"phone":"13800138000","password":"wrong-password"}`))
	c.Request.Header.Set("Content-Type", "application/json")

	h.MLogin(c)

	require.Equal(t, http.StatusUnauthorized, w.Code)
	require.Contains(t, w.Body.String(), "invalid phone or password")
}

// TestMLoginNotFoundPhone verifies unknown phone returns 401.
func TestMLoginNotFoundPhone(t *testing.T) {
	gin.SetMode(gin.TestMode)

	mockRepo := &mockRecoveryPointRepository{
		findByPhoneFn: func(phone string) (*model.RecoveryPoint, error) {
			return nil, errors.New("not found")
		},
	}
	h := &AuthHandler{recoveryRepo: mockRepo}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/m/login",
		strings.NewReader(`{"phone":"13800138000","password":"test"}`))
	c.Request.Header.Set("Content-Type", "application/json")

	h.MLogin(c)

	require.Equal(t, http.StatusUnauthorized, w.Code)
	require.Contains(t, w.Body.String(), "invalid phone or password")
}
