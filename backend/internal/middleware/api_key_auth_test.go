package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/errcode"
)

// apiKeyEngine wires APIKeyAuth in front of a trivial handler for contract testing.
func apiKeyEngine(t *testing.T, apiKey string) (*gin.Engine, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(&model.SysConfig{}))
	repo := repository.NewSysConfigRepository(db)
	if apiKey != "" {
		require.NoError(t, db.Create(&model.SysConfig{
			ConfigKey:   apiKeyConfigKey,
			ConfigValue: apiKey,
		}).Error)
	}

	r := gin.New()
	r.GET("/carbon/public", APIKeyAuth(repo), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})
	return r, db
}

func decodeCode(t *testing.T, w *httptest.ResponseRecorder) int {
	t.Helper()
	var body struct {
		Code int `json:"code"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	return body.Code
}

// TestAPIKeyAuthMissingHeader verifies a missing X-Api-Key is rejected with 401/2008.
func TestAPIKeyAuthMissingHeader(t *testing.T) {
	r, _ := apiKeyEngine(t, "secret")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/carbon/public", nil))

	require.Equal(t, http.StatusUnauthorized, w.Code)
	require.Equal(t, errcode.APIKeyInvalid, decodeCode(t, w))
}

// TestAPIKeyAuthWrongKey verifies a mismatched key is rejected with 401/2008.
func TestAPIKeyAuthWrongKey(t *testing.T) {
	r, _ := apiKeyEngine(t, "secret")
	req := httptest.NewRequest(http.MethodGet, "/carbon/public", nil)
	req.Header.Set("X-Api-Key", "wrong")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusUnauthorized, w.Code)
	require.Equal(t, errcode.APIKeyInvalid, decodeCode(t, w))
}

// TestAPIKeyAuthEmptyConfig verifies an empty configured key rejects all requests.
func TestAPIKeyAuthEmptyConfig(t *testing.T) {
	r, _ := apiKeyEngine(t, "") // config value left empty
	req := httptest.NewRequest(http.MethodGet, "/carbon/public", nil)
	req.Header.Set("X-Api-Key", "anything")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusUnauthorized, w.Code)
	require.Equal(t, errcode.APIKeyInvalid, decodeCode(t, w))
}

// TestAPIKeyAuthValidKey verifies the correct key passes through to the handler.
func TestAPIKeyAuthValidKey(t *testing.T) {
	r, _ := apiKeyEngine(t, "r12-secret-key")
	req := httptest.NewRequest(http.MethodGet, "/carbon/public", nil)
	req.Header.Set("X-Api-Key", "r12-secret-key")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
}
