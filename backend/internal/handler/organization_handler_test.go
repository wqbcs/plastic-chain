package handler_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/handler"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupOrgApp(t *testing.T) (*gin.Engine, *gorm.DB) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	err = db.AutoMigrate(&model.Organization{}, &model.SysConfig{})
	require.NoError(t, err)
	db.Create(&model.Organization{Name: "Test Org", Type: "PROCESSING_SHOP", Status: "ACTIVE"})
	db.Create(&model.Organization{Name: "Inactive Org", Type: "RECYCLING", Status: "INACTIVE"})
	db.Create(&model.Organization{Name: "Draft Org", Type: "SUPPLIER", Status: "DRAFT"})
	orgRepo := repository.NewOrganizationRepository(db)
	h := handler.NewOrganizationHandler(orgRepo, nil)
	app := gin.New()
	app.GET("/api/v1/orgs/active", h.ListActive)
	app.GET("/api/v1/orgs/admin", h.ListAdmin)
	app.POST("/api/v1/orgs", h.Create)
	app.PUT("/api/v1/orgs/:id", h.Update)
	app.DELETE("/api/v1/orgs/:id", h.Delete)
	return app, db
}

func TestOrgListActive_Success(t *testing.T) {
	app, _ := setupOrgApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/orgs/active", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	orgs, ok := resp["data"].(map[string]interface{})["organizations"]
	if !ok {
		t.Logf("Response body: %s", w.Body.String())
		t.Fatal("Missing 'organizations' key in response.data")
	}
	assert.NotEmpty(t, orgs)
}

func TestOrgListActive_Empty(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	err = db.AutoMigrate(&model.Organization{})
	require.NoError(t, err)
	orgRepo := repository.NewOrganizationRepository(db)
	h := handler.NewOrganizationHandler(orgRepo, nil)
	app := gin.New()
	app.GET("/api/v1/orgs/active", h.ListActive)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/orgs/active", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestOrgListAdmin_Success(t *testing.T) {
	app, _ := setupOrgApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/orgs/admin?page=1&page_size=10", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestOrgListAdmin_FilterByName(t *testing.T) {
	app, _ := setupOrgApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/orgs/admin?keyword=Test", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestOrgCreate_Success(t *testing.T) {
	app, _ := setupOrgApp(t)
	w := httptest.NewRecorder()
	body := `{"name":"New Org","type":"SUPPLIER","status":"ACTIVE"}`
	req := httptest.NewRequest("POST", "/api/v1/orgs", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)
}

func TestOrgCreate_EmptyName(t *testing.T) {
	app, _ := setupOrgApp(t)
	w := httptest.NewRecorder()
	body := `{"type":"SUPPLIER"}`
	req := httptest.NewRequest("POST", "/api/v1/orgs", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestOrgCreate_InvalidJSON(t *testing.T) {
	app, _ := setupOrgApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/orgs", bytes.NewBufferString(`{invalid`))
	req.Header.Set("Content-Type", "application/json")
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestOrgUpdate_Success(t *testing.T) {
	app, db := setupOrgApp(t)
	var org model.Organization
	db.First(&org, "name = ?", "Test Org")
	w := httptest.NewRecorder()
	body := fmt.Sprintf(`{"name":"Updated Org %d"}`, org.ID)
	req := httptest.NewRequest("PUT", fmt.Sprintf("/api/v1/orgs/%d", org.ID), bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestOrgUpdate_InvalidID(t *testing.T) {
	app, _ := setupOrgApp(t)
	w := httptest.NewRecorder()
	body := `{"name":"Updated"}`
	req := httptest.NewRequest("PUT", "/api/v1/orgs/invalid", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestOrgUpdate_EmptyBody(t *testing.T) {
	app, db := setupOrgApp(t)
	var org model.Organization
	db.First(&org, "name = ?", "Test Org")
	w := httptest.NewRecorder()
	req := httptest.NewRequest("PUT", fmt.Sprintf("/api/v1/orgs/%d", org.ID), nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestOrgDelete_Success(t *testing.T) {
	app, db := setupOrgApp(t)
	var org model.Organization
	db.First(&org, "name = ?", "Test Org")
	w := httptest.NewRecorder()
	req := httptest.NewRequest("DELETE", fmt.Sprintf("/api/v1/orgs/%d", org.ID), nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestOrgDelete_InvalidID(t *testing.T) {
	app, _ := setupOrgApp(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("DELETE", "/api/v1/orgs/invalid", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

var _ dto.ListQuery

// ===== OrganizationListActive/ListAdmin error path tests =====

func TestOrgListActive_DBError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Organization{}))
	sqlDB, _ := db.DB()
	sqlDB.Close()

	orgRepo := repository.NewOrganizationRepository(db)
	h := handler.NewOrganizationHandler(orgRepo, nil)
	app := gin.New()
	app.GET("/api/v1/orgs/active", h.ListActive)

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/orgs/active", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestOrgListAdmin_DBError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Organization{}))
	sqlDB, _ := db.DB()
	sqlDB.Close()

	orgRepo := repository.NewOrganizationRepository(db)
	h := handler.NewOrganizationHandler(orgRepo, nil)
	app := gin.New()
	app.GET("/api/v1/orgs/admin", h.ListAdmin)

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/orgs/admin?page=1&page_size=10", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

// ===== Organization Update with cert service error =====

type mockOrgCertServiceForOrgHandler struct {
	updateCertErr error
}

func (m *mockOrgCertServiceForOrgHandler) UpdateCert(orgID, operatorID uint64, fields service.OrgCertUpdateFields) error {
	return m.updateCertErr
}

func (m *mockOrgCertServiceForOrgHandler) GetProducerCert(orgID uint64) (*service.ProducerView, error) {
	return nil, nil
}

func (m *mockOrgCertServiceForOrgHandler) VerifyOrgCert(orgID uint64) (*service.OrgCertVerifyResp, error) {
	return nil, nil
}

func (m *mockOrgCertServiceForOrgHandler) VerifyOrgChain() (*service.ProducerChainVerifyResult, error) {
	return nil, nil
}

func (m *mockOrgCertServiceForOrgHandler) ProducerCheckpoint() (*service.ProducerCheckpointResult, error) {
	return nil, nil
}

func TestOrgUpdate_CertFieldWithError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Organization{}))
	db.Create(&model.Organization{Name: "Cert Org", Type: "PROCESSING_SHOP", Status: "ACTIVE"})

	orgRepo := repository.NewOrganizationRepository(db)
	certSvc := &mockOrgCertServiceForOrgHandler{updateCertErr: fmt.Errorf("cert service down")}
	h := handler.NewOrganizationHandler(orgRepo, certSvc)
	app := gin.New()
	app.PUT("/api/v1/orgs/:id", h.Update)

	var org model.Organization
	db.First(&org, "name = ?", "Cert Org")
	body := fmt.Sprintf(`{"certified":true,"cert_type":"ISO14001"}`)
	req := httptest.NewRequest("PUT", fmt.Sprintf("/api/v1/orgs/%d", org.ID), bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.ServeHTTP(w, req)
	// Cert service error → 500
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestOrgUpdate_NothingToUpdate(t *testing.T) {
	app, db := setupOrgApp(t)
	var org model.Organization
	db.First(&org, "name = ?", "Test Org")
	// Send body with no updatable fields (empty JSON is a bind error, use whitespace)
	body := `{"name":""}`
	req := httptest.NewRequest("PUT", fmt.Sprintf("/api/v1/orgs/%d", org.ID), bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestOrgUpdate_CertFieldsSuccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Organization{}))
	db.Create(&model.Organization{Name: "Cert Org", Type: "PROCESSING_SHOP", Status: "ACTIVE"})

	orgRepo := repository.NewOrganizationRepository(db)
	certSvc := &mockOrgCertServiceForOrgHandler{} // no error
	h := handler.NewOrganizationHandler(orgRepo, certSvc)
	app := gin.New()
	app.PUT("/api/v1/orgs/:id", h.Update)

	var org model.Organization
	db.First(&org, "name = ?", "Cert Org")
	body := fmt.Sprintf(`{"certified":true,"cert_type":"ISO14001","cert_no":"CERT-001"}`)
	req := httptest.NewRequest("PUT", fmt.Sprintf("/api/v1/orgs/%d", org.ID), bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

// ===== Organization Delete DB error path =====

func TestOrgDelete_DBError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Organization{}))
	// Close DB to force query errors
	sqlDB, _ := db.DB()
	sqlDB.Close()

	orgRepo := repository.NewOrganizationRepository(db)
	h := handler.NewOrganizationHandler(orgRepo, nil)
	app := gin.New()
	app.DELETE("/api/v1/orgs/:id", h.Delete)

	w := httptest.NewRecorder()
	req := httptest.NewRequest("DELETE", "/api/v1/orgs/1", nil)
	app.ServeHTTP(w, req)
	// With closed DB, should return 500
	require.Equal(t, http.StatusInternalServerError, w.Code)
}
