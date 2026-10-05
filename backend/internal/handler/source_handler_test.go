package handler_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/handler"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// setupSourceApp builds an isolated handler app with a migrated in-memory DB and
// one seeded product (code "123") so the trace + poster endpoints resolve to the
// real 200/404 behavior instead of a missing-table 500.
func setupSourceApp(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&model.Product{}, &model.SourceRecord{}, &model.CarbonEquivalence{}))

	productRepo := repository.NewProductRepository(db)
	batchRepo := repository.NewProductionBatchRepository(db)
	orgRepo := repository.NewOrganizationRepository(db)
	sourceRepo := repository.NewSourceRecordRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	orgCertSvc := &mockOrgCertService{}
	sourceSvc := service.NewSourceProductService(productRepo, batchRepo, orgRepo, sourceRepo, orgCertSvc, carbonRepo)

	// Seed a real product so trace/poster resolve (not 404).
	require.NoError(t, db.Create(&model.Product{
		UniqueCode:   "123",
		MaterialType: "HDPE",
		ProductName:  "循环单元板",
		Status:       "AVAILABLE",
	}).Error)

	h := handler.NewSourceHandler(productRepo, sourceSvc, "https://trace.example.com")
	app := gin.New()
	app.GET("/api/v1/source/:code", h.GetSource)
	app.POST("/api/v1/source/:code/poster", h.GeneratePoster)
	return app
}

// mockOrgCertService implements minimal OrganizationCertService for testing
type mockOrgCertService struct{}

func (m *mockOrgCertService) UpdateCert(orgID, operatorID uint64, fields service.OrgCertUpdateFields) error {
	return nil
}

func (m *mockOrgCertService) GetProducerCert(orgID uint64) (*service.ProducerView, error) {
	return nil, nil
}

func (m *mockOrgCertService) VerifyOrgCert(orgID uint64) (*service.OrgCertVerifyResp, error) {
	return nil, nil
}

func (m *mockOrgCertService) VerifyOrgChain() (*service.ProducerChainVerifyResult, error) {
	return nil, nil
}

func (m *mockOrgCertService) ProducerCheckpoint() (*service.ProducerCheckpointResult, error) {
	return nil, nil
}

func TestSourceGetSource_NotFound(t *testing.T) {
	app := setupSourceApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/source/NONEXIST", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusNotFound, w.Code)
}

func TestSourceGetSource_Exists(t *testing.T) {
	app := setupSourceApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/source/123", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestSourceGeneratePoster_Success(t *testing.T) {
	app := setupSourceApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/source/123/poster", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestSourceGeneratePoster_ZeroID(t *testing.T) {
	app := setupSourceApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/source/0/poster", nil)
	app.ServeHTTP(w, req)
	// "0" is a non-empty code but no such product exists -> 404 (not 200).
	require.Equal(t, http.StatusNotFound, w.Code)
}

func TestSourceGeneratePoster_EmptyID(t *testing.T) {
	app := setupSourceApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/source//poster", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}
