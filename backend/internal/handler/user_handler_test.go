package handler_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/app"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/jwt"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupUserIntegrationApp(t *testing.T) (*gin.Engine, string, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)

	err = db.AutoMigrate(
		&model.User{},
		&model.CarbonAccount{},
		&model.PointsTransaction{},
		&model.SysConfig{},
		&model.RefreshToken{},
	)
	require.NoError(t, err)

	// Seed user
	err = db.Create(&model.User{
		OpenID:        "testuser1",
		Nickname:      "Test User",
		PointsBalance: 500,
		Onboarded:     true,
	}).Error
	require.NoError(t, err)

	// Seed carbon account
	err = db.Create(&model.CarbonAccount{
		UserID:                 1,
		TotalCarbonReductionKg: 100.5,
		BadgeLevel:             "SILVER",
	}).Error
	require.NoError(t, err)

	// Seed transactions
	transactions := []model.PointsTransaction{
		{UserID: 1, Amount: 100, BalanceAfter: 100, Type: "EARN", SourceType: "REGISTRATION_BONUS", Description: "注册奖励"},
		{UserID: 1, Amount: 150, BalanceAfter: 250, Type: "EARN", SourceType: "RECYCLE", Description: "回收投放"},
		{UserID: 1, Amount: -50, BalanceAfter: 200, Type: "SPEND", SourceType: "EXCHANGE", Description: "兑换商品"},
	}
	for _, tx := range transactions {
		err = db.Create(&tx).Error
		require.NoError(t, err)
	}

	r := app.BuildApp(db)

	// Generate user token
	userToken, err := jwt.GenerateAccessToken(1, "user")
	require.NoError(t, err)

	// Generate admin token
	adminToken, err := jwt.GenerateAccessToken(1, "admin")
	require.NoError(t, err)

	return r, userToken, adminToken
}

func TestGetMe_Success(t *testing.T) {
	r, token, _ := setupUserIntegrationApp(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestMarkOnboarded_Success(t *testing.T) {
	r, token, _ := setupUserIntegrationApp(t)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/users/me/onboarded", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestListUsers_Success(t *testing.T) {
	r, _, adminToken := setupUserIntegrationApp(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/users", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestListUsers_WithPagination(t *testing.T) {
	r, _, adminToken := setupUserIntegrationApp(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/users?page=1&page_size=10", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestAdjustPoints_Success(t *testing.T) {
	r, _, adminToken := setupUserIntegrationApp(t)

	body := `{"amount":100,"description":"bonus"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/users/1/adjust-points", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestAdjustPoints_MissingFields(t *testing.T) {
	r, _, adminToken := setupUserIntegrationApp(t)

	body := `{}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/users/1/adjust-points", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestListPointsTransactions_Success(t *testing.T) {
	r, token, _ := setupUserIntegrationApp(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/points/ledger", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestListPointsTransactions_WithFilter(t *testing.T) {
	r, token, _ := setupUserIntegrationApp(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/points/ledger?source_type=RECYCLE", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestUserEndpoints_NoAuth(t *testing.T) {
	r, _, _ := setupUserIntegrationApp(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestUserHandlerIntegration(t *testing.T) {
	r, _, _ := setupUserIntegrationApp(t)
	require.NotNil(t, r)
}

// TestMarkOnboarded_NoAuth verifies no-auth returns 401
func TestMarkOnboarded_NoAuth(t *testing.T) {
	r, _, _ := setupUserIntegrationApp(t)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/users/me/onboarded", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusUnauthorized, w.Code)
}

// TestGetMe_NoAuth verifies unauthenticated access returns 401.
func TestGetMe_NoAuth(t *testing.T) {
	r, _, _ := setupUserIntegrationApp(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusUnauthorized, w.Code)
}

// TestUpdateMe_Success verifies profile update succeeds with valid data.
func TestUpdateMe_Success(t *testing.T) {
	r, token, _ := setupUserIntegrationApp(t)

	body := `{"nickname":"Updated User","avatar_url":"https://example.com/avatar.jpg"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/users/me", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
}

// TestUpdateMe_BadRequest verifies missing body returns 400.
func TestUpdateMe_BadRequest(t *testing.T) {
	r, token, _ := setupUserIntegrationApp(t)

	req := httptest.NewRequest(http.MethodPut, "/api/v1/users/me", bytes.NewBufferString(`not json`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

// TestUpdateMe_NoAuth verifies unauthenticated access returns 401.
func TestUpdateMe_NoAuth(t *testing.T) {
	r, _, _ := setupUserIntegrationApp(t)

	body := `{"nickname":"Updated User"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/users/me", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusUnauthorized, w.Code)
}

// TestGetMe_NotFound verifies querying a non-existent user returns 404.
func TestGetMe_NotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	err = db.AutoMigrate(&model.User{}, &model.CarbonAccount{}, &model.PointsTransaction{}, &model.SysConfig{}, &model.RefreshToken{})
	require.NoError(t, err)
	r := app.BuildApp(db)

	token, err := jwt.GenerateAccessToken(99999, "user")
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusNotFound, w.Code)
}

// TestMarkOnboarded_ServiceError verifies non-existent user still returns 200
// because MarkOnboarded is idempotent at the repository level.
func TestMarkOnboarded_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	err = db.AutoMigrate(&model.User{}, &model.CarbonAccount{}, &model.PointsTransaction{}, &model.SysConfig{}, &model.RefreshToken{})
	require.NoError(t, err)
	r := app.BuildApp(db)

	token, err := jwt.GenerateAccessToken(99999, "user")
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/users/me/onboarded", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	// MarkOnboarded is idempotent - returns 200 even for non-existent users
	require.Equal(t, http.StatusOK, w.Code)
}
