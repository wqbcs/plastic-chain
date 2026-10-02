package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/app"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestCarbonEquivalents(t *testing.T) {
	gin.SetMode(gin.TestMode)
	os.Setenv("JWT_SECRET", "test-secret-key-for-jwt-signing-at-least-32-chars!!")
	if err := jwt.Init(os.Getenv("JWT_SECRET")); err != nil {
		t.Fatalf("jwt.Init failed: %v", err)
	}

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)

	err = db.AutoMigrate(
		&model.User{},
		&model.CarbonAccount{},
		&model.PointsTransaction{},
		&model.RecyclingOrder{},
		&model.CarbonCoefficient{},
		&model.CarbonEquivalence{},
		&model.RecoveryPoint{},
		&model.SysConfig{},
		&model.RefreshToken{},
		&model.Challenge{},
	)
	require.NoError(t, err)

	// Seed API key for carbon endpoint
	err = db.Create(&model.SysConfig{
		ConfigKey:   "carbon.wellbeing.api_key",
		ConfigValue: "test-open-key",
	}).Error
	require.NoError(t, err)

	// Seed equivalences
	err = db.Create(&model.CarbonEquivalence{
		Name:       "私家车行驶",
		Unit:       "公里",
		Factor:     0.21,
		SourceName: "IPCC 2021",
		SourceURL:  "https://ipcc.ch",
		Version:    "2021",
	}).Error
	require.NoError(t, err)

	err = db.Create(&model.CarbonEquivalence{
		Name:       "树木日固碳",
		Unit:       "棵·天",
		Factor:     0.016,
		SourceName: "FAO",
		SourceURL:  "https://fao.org",
		Version:    "2020",
	}).Error
	require.NoError(t, err)

	r := app.BuildApp(db)

	// Happy path: carbon_kg=3.2
	req := httptest.NewRequest(http.MethodGet, "/api/v1/carbon/equivalents?carbon_kg=3.2", nil)
	req.Header.Set("X-Api-Key", "test-open-key")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var body map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &body)
	data, ok := body["data"].(map[string]interface{})
	require.True(t, ok)
	eqs, ok := data["equivalents"].([]interface{})
	require.True(t, ok)
	require.Len(t, eqs, 2)
	first := eqs[0].(map[string]interface{})
	assert.Equal(t, "私家车行驶", first["name"])
	assert.InDelta(t, 3.2/0.21, first["value"], 0.01)

	// Missing carbon_kg
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/carbon/equivalents", nil)
	req2.Header.Set("X-Api-Key", "test-open-key")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	assert.Equal(t, http.StatusBadRequest, w2.Code)

	// Invalid carbon_kg
	req3 := httptest.NewRequest(http.MethodGet, "/api/v1/carbon/equivalents?carbon_kg=abc", nil)
	req3.Header.Set("X-Api-Key", "test-open-key")
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)
	assert.Equal(t, http.StatusBadRequest, w3.Code)
}
