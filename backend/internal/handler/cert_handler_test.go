package handler_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/handler"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockCertService implements service.CertService for testing
type mockCertService struct {
	listMineErr           error
	listMineRecords       []model.CertRecord
	issueCertErr          error
	issueCertResult       *model.CertRecord
	getByCertNoErr        error
	getByCertNoRecord     *model.CertRecord
	getPublicViewErr      error
	getPublicViewResult   *service.CarbonPublicView
	verifyCertErr         error
	verifyCertResult      *service.CertVerifyResult
	verifyChainErr        error
	verifyChainResult     *service.ChainVerifyResult
	checkpointErr         error
	checkpointResult      *service.ChainCheckpoint
	merkleRootErr         error
	merkleRootResult      *service.MerkleRootResult
	issueTeamCarbonErr    error
	issueTeamCarbonResult *model.CertRecord
}

func (m *mockCertService) ListMine(userID uint64) ([]model.CertRecord, error) {
	return m.listMineRecords, m.listMineErr
}

func (m *mockCertService) IssueCert(userID uint64, req service.IssueCertReq) (*model.CertRecord, error) {
	return m.issueCertResult, m.issueCertErr
}

func (m *mockCertService) IssueTeamCarbon(carbonKg float64, operatorID uint64) (*model.CertRecord, error) {
	return m.issueTeamCarbonResult, m.issueTeamCarbonErr
}

func (m *mockCertService) GetByCertNo(no string) (*model.CertRecord, error) {
	return m.getByCertNoRecord, m.getByCertNoErr
}

func (m *mockCertService) GetPublicView(userID, teamID uint64) (*service.CarbonPublicView, error) {
	return m.getPublicViewResult, m.getPublicViewErr
}

func (m *mockCertService) VerifyCert(certNo string) (*service.CertVerifyResult, error) {
	return m.verifyCertResult, m.verifyCertErr
}

func (m *mockCertService) VerifyChain() (*service.ChainVerifyResult, error) {
	return m.verifyChainResult, m.verifyChainErr
}

func (m *mockCertService) Checkpoint() (*service.ChainCheckpoint, error) {
	return m.checkpointResult, m.checkpointErr
}

func (m *mockCertService) MerkleRoot() (*service.MerkleRootResult, error) {
	return m.merkleRootResult, m.merkleRootErr
}

func setupCertHandler(t *testing.T) (*gin.Engine, *mockCertService) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	svc := &mockCertService{}
	h := handler.NewCertHandler(svc)
	app := gin.New()
	app.GET("/api/v1/certs/my", h.MyCertificates)
	app.POST("/api/v1/certs/issue", h.Issue)
	app.GET("/api/v1/certs/:cert_no", h.View)
	app.GET("/api/v1/certs/public", h.PublicCarbon)
	return app, svc
}

func TestCertMyCertificates_Success(t *testing.T) {
	app, svc := setupCertHandler(t)
	svc.listMineRecords = []model.CertRecord{{CertNo: "CERT-001"}}
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/certs/my", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	assert.Contains(t, resp, "data")
}

func TestCertMyCertificates_ServiceError(t *testing.T) {
	app, svc := setupCertHandler(t)
	svc.listMineErr = assert.AnError
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/certs/my", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestCertIssue_Success(t *testing.T) {
	app, svc := setupCertHandler(t)
	svc.issueCertResult = &model.CertRecord{CertNo: "CERT-002"}
	w := httptest.NewRecorder()
	body, _ := json.Marshal(map[string]interface{}{"subject_type": "USER", "subject_id": 1})
	req := httptest.NewRequest("POST", "/api/v1/certs/issue", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)
}

func TestCertIssue_InvalidBody(t *testing.T) {
	app, _ := setupCertHandler(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/certs/issue", bytes.NewReader([]byte(`{invalid`)))
	req.Header.Set("Content-Type", "application/json")
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestCertIssue_ServiceError(t *testing.T) {
	app, svc := setupCertHandler(t)
	svc.issueCertErr = assert.AnError
	w := httptest.NewRecorder()
	body, _ := json.Marshal(map[string]interface{}{"subject_type": "USER", "subject_id": 1})
	req := httptest.NewRequest("POST", "/api/v1/certs/issue", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestCertView_Success(t *testing.T) {
	app, svc := setupCertHandler(t)
	svc.getByCertNoRecord = &model.CertRecord{CertNo: "CERT-001"}
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/certs/CERT-001", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestCertView_MissingCertNo(t *testing.T) {
	app, _ := setupCertHandler(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/certs/", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusNotFound, w.Code)
}

func TestCertView_ServiceError(t *testing.T) {
	app, svc := setupCertHandler(t)
	svc.getByCertNoErr = assert.AnError
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/certs/CERT-001", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestCertPublicCarbon_Success(t *testing.T) {
	app, svc := setupCertHandler(t)
	svc.getPublicViewResult = &service.CarbonPublicView{TotalCarbonReductionKg: 100.0}
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/certs/public", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestCertPublicCarbon_ServiceError(t *testing.T) {
	app, svc := setupCertHandler(t)
	svc.getPublicViewErr = assert.AnError
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/certs/public", nil)
	app.ServeHTTP(w, req)
	require.Equal(t, http.StatusInternalServerError, w.Code)
}
