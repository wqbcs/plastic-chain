package handler_test

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/handler"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
)

type fakeCarbonService struct {
	coefficients []model.CarbonCoefficient
	importCount  int
	listErr      error
	upsertErr    error
	importSvcErr error
	exportErr    error
}

func (f *fakeCarbonService) List() ([]model.CarbonCoefficient, error) {
	return f.coefficients, f.listErr
}

func (f *fakeCarbonService) Upsert(coeff *model.CarbonCoefficient) error {
	return f.upsertErr
}

func (f *fakeCarbonService) Import(rows []model.CarbonCoefficient) (int, error) {
	return f.importCount, f.importSvcErr
}

func (f *fakeCarbonService) Export() ([]model.CarbonCoefficient, error) {
	return f.coefficients, f.exportErr
}

func (f *fakeCarbonService) ListMethodology() ([]model.CarbonCoefficient, error) {
	return f.coefficients, f.listErr
}

func setupCarbonHandler(t *testing.T) (*gin.Engine, *handler.CarbonHandler) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	fake := &fakeCarbonService{
		coefficients: []model.CarbonCoefficient{
		{MaterialType: "HDPE", RecycleReductionFactor: 0.5, FactorUnit: "kgCO2e/kg"},
	},
		importCount: 2,
	}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/carbon-coefficients", nil)

	// Fake carbon repo with ListEquivalences
	type fakeCarbonRepo struct {
		equivalences []model.CarbonEquivalence
	}
	_ = fakeCarbonRepo{}

	h := handler.NewCarbonHandler(fake, nil)

	// Set up routes
	r := gin.New()
	v1 := r.Group("/api/v1")
	{
		admin := v1.Group("/admin")
		admin.Use(func(c *gin.Context) {
			c.Set("admin_id", uint64(1))
			c.Set("role", "admin")
			c.Next()
		})
		{
			admin.GET("/carbon-coefficients", h.List)
			admin.POST("/carbon-coefficients", h.Upsert)
			admin.POST("/carbon-coefficients/import", h.Import)
			admin.GET("/carbon-coefficients/export", h.Export)
		}
	}

	return r, h
}

func TestCarbonList_Success(t *testing.T) {
	r, _ := setupCarbonHandler(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/carbon-coefficients", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestCarbonList_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fake := &fakeCarbonService{listErr: errors.New("db error")}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/carbon-coefficients", nil)
	c.Set("admin_id", uint64(1))
	c.Set("role", "admin")

	h := handler.NewCarbonHandler(fake, nil)
	h.List(c)

	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestCarbonUpsert_Success(t *testing.T) {
	r, _ := setupCarbonHandler(t)

	body := `{"material_type":"PP","recycle_reduction_factor":0.6}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/carbon-coefficients", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestCarbonUpsert_MissingMaterialType(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fake := &fakeCarbonService{}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/carbon-coefficients", nil)
	c.Set("admin_id", uint64(1))
	c.Set("role", "admin")

	h := handler.NewCarbonHandler(fake, nil)
	h.Upsert(c)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestCarbonImport_Success(t *testing.T) {
	r, _ := setupCarbonHandler(t)

	body := `[{"material_type":"PET","recycle_reduction_factor":0.4}]`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/carbon-coefficients/import", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestCarbonImport_InvalidJSON(t *testing.T) {
	r, _ := setupCarbonHandler(t)

	body := `not-json`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/carbon-coefficients/import", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestCarbonExport_Success(t *testing.T) {
	r, _ := setupCarbonHandler(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/carbon-coefficients/export", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestCarbonMethodology_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fake := &fakeCarbonService{}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/carbon/methodology", nil)

	h := handler.NewCarbonHandler(fake, nil)
	h.Methodology(c)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestCarbonEquivalents_Success(t *testing.T) {
	// Skip: requires real CarbonRepository for ListEquivalences
	t.Skip("requires real database for equivalences")
}

func TestCarbonEquivalents_MissingParam(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fake := &fakeCarbonService{}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/carbon/equivalents", nil)

	h := handler.NewCarbonHandler(fake, nil)
	h.Equivalents(c)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestCarbonEquivalents_InvalidParam(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fake := &fakeCarbonService{}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/carbon/equivalents?carbon_kg=abc", nil)

	h := handler.NewCarbonHandler(fake, nil)
	h.Equivalents(c)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestCarbonHandlerFields(t *testing.T) {
	fake := &fakeCarbonService{}
	h := handler.NewCarbonHandler(fake, nil)
	require.NotNil(t, h)
}

func TestCarbonUpsert_MaterialTypeFromPath(t *testing.T) {
	gin.SetMode(gin.TestMode)

	fake := &fakeCarbonService{}
	h := handler.NewCarbonHandler(fake, nil)

	r := gin.New()
	v1 := r.Group("/api/v1")
	{
		admin := v1.Group("/admin")
		admin.Use(func(c *gin.Context) {
			c.Set("admin_id", uint64(1))
			c.Set("role", "admin")
			c.Next()
		})
		admin.PUT("/carbon-coefficients/:material", h.Upsert)
	}

	// Empty body - material_type should come from path param
	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/carbon-coefficients/PP", bytes.NewBufferString("{}"))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestCarbonUpsert_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fake := &fakeCarbonService{upsertErr: errors.New("db error")}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/carbon-coefficients", bytes.NewBufferString(`{"material_type":"PP"}`))
	c.Set("admin_id", uint64(1))
	c.Set("role", "admin")

	h := handler.NewCarbonHandler(fake, nil)
	h.Upsert(c)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestCarbonExport_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fake := &fakeCarbonService{exportErr: errors.New("export error")}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/carbon-coefficients/export", nil)
	c.Set("admin_id", uint64(1))
	c.Set("role", "admin")

	h := handler.NewCarbonHandler(fake, nil)
	h.Export(c)

	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestCarbonMethodology_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fake := &fakeCarbonService{listErr: errors.New("methodology error")}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/carbon/methodology", nil)

	h := handler.NewCarbonHandler(fake, nil)
	h.Methodology(c)

	require.Equal(t, http.StatusInternalServerError, w.Code)
}
