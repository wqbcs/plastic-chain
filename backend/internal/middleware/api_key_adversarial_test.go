package middleware

import (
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

// TestAPIKeyAuthEmptyStringHeader verifies an explicitly-empty X-Api-Key value
// (header present but blank) is rejected with 401/2008, not treated as valid.
func TestAPIKeyAuthEmptyStringHeader(t *testing.T) {
	r, _ := apiKeyEngine(t, "r12-secret-key")
	req := httptest.NewRequest(http.MethodGet, "/carbon/public", nil)
	req.Header.Set("X-Api-Key", "") // present but empty
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusUnauthorized, w.Code)
	require.Equal(t, errcode.APIKeyInvalid, decodeCode(t, w))
}

// TestAPIKeyAuthCaseSensitive verifies the API key comparison is case-sensitive:
// a key differing only in case must be rejected.
func TestAPIKeyAuthCaseSensitive(t *testing.T) {
	r, _ := apiKeyEngine(t, "r12-secret-key")
	req := httptest.NewRequest(http.MethodGet, "/carbon/public", nil)
	req.Header.Set("X-Api-Key", "R12-SECRET-KEY") // wrong case
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusUnauthorized, w.Code)
	require.Equal(t, errcode.APIKeyInvalid, decodeCode(t, w))
}

// TestAPIKeyAuthWhitespaceRejected verifies surrounding whitespace (a common
// copy-paste mistake) is NOT silently trimmed into a valid key.
func TestAPIKeyAuthWhitespaceRejected(t *testing.T) {
	r, _ := apiKeyEngine(t, "r12-secret-key")
	req := httptest.NewRequest(http.MethodGet, "/carbon/public", nil)
	req.Header.Set("X-Api-Key", " r12-secret-key ") // leading/trailing spaces
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusUnauthorized, w.Code)
	require.Equal(t, errcode.APIKeyInvalid, decodeCode(t, w))
}

// TestAPIKeyAuthOnlyGuardsCarbonPublic verifies the middleware is mounted ONLY on
// the /carbon/public group: an unrelated route without the header must still
// succeed, while /carbon/public without the header is rejected.
func TestAPIKeyAuthOnlyGuardsCarbonPublic(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.SysConfig{}))
	repo := repository.NewSysConfigRepository(db)
	require.NoError(t, db.Create(&model.SysConfig{ConfigKey: apiKeyConfigKey, ConfigValue: "r12-secret-key"}).Error)

	r := gin.New()
	r.GET("/carbon/public", APIKeyAuth(repo), func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
	r.GET("/other", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })

	// /other is NOT protected -> 200 even without the key.
	reqOther := httptest.NewRequest(http.MethodGet, "/other", nil)
	wOther := httptest.NewRecorder()
	r.ServeHTTP(wOther, reqOther)
	require.Equal(t, http.StatusOK, wOther.Code, "non-carbon route must not require the api key")

	// /carbon/public IS protected -> 401 without the key.
	reqPub := httptest.NewRequest(http.MethodGet, "/carbon/public", nil)
	wPub := httptest.NewRecorder()
	r.ServeHTTP(wPub, reqPub)
	require.Equal(t, http.StatusUnauthorized, wPub.Code)
	require.Equal(t, errcode.APIKeyInvalid, decodeCode(t, wPub))
}
