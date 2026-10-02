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
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// TestCarbonMethodologyEndpoint tests the CO-5 methodology endpoint via real app.BuildApp.
func TestCarbonMethodologyEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	os.Setenv("JWT_SECRET", "test-secret-key-for-jwt-signing-at-least-32-chars!!")
	if err := jwt.Init(os.Getenv("JWT_SECRET")); err != nil { t.Fatalf("jwt.Init failed: %v", err) }
	
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	
	err = db.AutoMigrate(
		&model.User{},
		&model.CarbonAccount{},
		&model.PointsTransaction{},
		&model.RecyclingOrder{},
		&model.CarbonCoefficient{},
		&model.RecoveryPoint{},
		&model.SysConfig{},
		&model.RefreshToken{},
		&model.Challenge{},
	)
	require.NoError(t, err)
	
	// Seed a coefficient with CO-5 fields
	err = db.Create(&model.CarbonCoefficient{
		MaterialType:           "PET",
		RecycleReductionFactor: 2.35,
		FactorUnit:             "kgCO₂e/kg",
		SourceName:             "IPCC 2021",
		StandardVersion:        "v2.4.1",
		SourceURL:              "https://www.ipcc.ch/report/ar6/wg3/",
		Boundary:               "仅计入材料替代减排，不含运输与分拣能耗",
		UncertaintyNote:        "±15%（基于行业平均值估算）",
		IsActive:               true,
	}).Error
	require.NoError(t, err)
	
	// Seed API key for carbon endpoint
	err = db.Create(&model.SysConfig{
		ConfigKey:   "carbon.wellbeing.api_key",
		ConfigValue: "test-open-key",
	}).Error
	require.NoError(t, err)
	
	r := app.BuildApp(db)
	
	// Test /api/v1/carbon/methodology with API key
	req := httptest.NewRequest(http.MethodGet, "/api/v1/carbon/methodology", nil)
	req.Header.Set("X-Api-Key", "test-open-key")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	
	require.Equal(t, http.StatusOK, w.Code)
	
	var resp map[string]interface{}
	err = json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	
	// response.Success wraps in {code:0, message:"success", data:{...}}
	data, ok := resp["data"].(map[string]interface{})
	require.True(t, ok, "response should have data field")
	
	// Check methodology wrapper
	require.Equal(t, "简化排放因子法", data["methodology"])
	require.Contains(t, data["disclaimer"], "LCA")
	
	coeffs, ok := data["coefficients"].([]interface{})
	require.True(t, ok)
	require.Len(t, coeffs, 1)
	
	first := coeffs[0].(map[string]interface{})
	require.Equal(t, "PET", first["material_type"])
	require.Equal(t, "IPCC 2021", first["source_name"])
	require.Equal(t, "v2.4.1", first["standard_version"])
	require.Equal(t, "仅计入材料替代减排，不含运输与分拣能耗", first["boundary"])
	require.Equal(t, "±15%（基于行业平均值估算）", first["uncertainty_note"])
}

// TestCarbonMethodologyEndpoint_NoKey tests that the endpoint requires API key.
func TestCarbonMethodologyEndpoint_NoKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, r := setupMinimalDB(t)
	_ = db
	
	req := httptest.NewRequest(http.MethodGet, "/api/v1/carbon/methodology", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	
	require.Equal(t, http.StatusUnauthorized, w.Code)
}

// setupMinimalDB creates a minimal in-memory DB for carbon tests.
func setupMinimalDB(t *testing.T) (*gorm.DB, *gin.Engine) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	
	err = db.AutoMigrate(
		&model.User{},
		&model.CarbonAccount{},
		&model.PointsTransaction{},
		&model.RecyclingOrder{},
		&model.CarbonCoefficient{},
		&model.RecoveryPoint{},
		&model.SysConfig{},
		&model.RefreshToken{},
		&model.Challenge{},
	)
	require.NoError(t, err)
	
	r := app.BuildApp(db)
	return db, r
}
