package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
)

type mockDispatchService struct{}

func (m *mockDispatchService) Recommend(lat, lng, weight float64, material string) ([]service.CandidatePoint, error) {
	return []service.CandidatePoint{}, nil
}

func (m *mockDispatchService) Assign(orderID, userID, preferredPointID uint64, lat, lng, weight float64, material string) (*model.DispatchTask, error) {
	return &model.DispatchTask{}, nil
}

func (m *mockDispatchService) Reassign(taskID, newPointID, operatorID uint64, note string) (*model.DispatchTask, error) {
	return &model.DispatchTask{}, nil
}

func (m *mockDispatchService) ComputeSavedCarbon(baselineKm, assignedKm, weightKg float64, material string) float64 {
	return 1.0
}

func (m *mockDispatchService) SumSavedCarbon(from, to string) (float64, error) {
	return 100.0, nil
}

func (m *mockDispatchService) GetByOrder(orderID uint64) (*model.DispatchTask, error) {
	return &model.DispatchTask{}, nil
}

func (m *mockDispatchService) Board(date string) ([]service.PointLoad, error) {
	return []service.PointLoad{}, nil
}

func (m *mockDispatchService) ListTasks(page, pageSize int, status string) ([]model.DispatchTask, int64, error) {
	return []model.DispatchTask{}, 0, nil
}

// IsCandidate 默认按「这个点可以收」回答，handler 测试关注的是信封与状态码。
func (m *mockDispatchService) IsCandidate(pointID uint64, lat, lng, weight float64, material string) (bool, error) {
	return pointID != 0, nil
}

type mockCertService struct{}

func (m *mockCertService) IssueTeamCarbon(carbonKg float64, operatorID uint64) (*model.CertRecord, error) {
	return &model.CertRecord{}, nil
}

func (m *mockCertService) IssueCert(userID uint64, req service.IssueCertReq) (*model.CertRecord, error) {
	return &model.CertRecord{}, nil
}

func (m *mockCertService) GetPublicView(userID, teamID uint64) (*service.CarbonPublicView, error) {
	return &service.CarbonPublicView{}, nil
}

func (m *mockCertService) GetByCertNo(no string) (*model.CertRecord, error) {
	return &model.CertRecord{}, nil
}

func (m *mockCertService) ListMine(userID uint64) ([]model.CertRecord, error) {
	return []model.CertRecord{}, nil
}

func (m *mockCertService) VerifyCert(certNo string) (*service.CertVerifyResult, error) {
	return &service.CertVerifyResult{}, nil
}

func (m *mockCertService) VerifyChain() (*service.ChainVerifyResult, error) {
	return &service.ChainVerifyResult{}, nil
}

func (m *mockCertService) Checkpoint() (*service.ChainCheckpoint, error) {
	return &service.ChainCheckpoint{}, nil
}

func (m *mockCertService) MerkleRoot() (*service.MerkleRootResult, error) {
	return &service.MerkleRootResult{}, nil
}

func TestDispatchHandler_Board(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewDispatchHandler(&mockDispatchService{}, &mockCertService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/dispatch/board?date=2026-01-01", nil)

	svc.Board(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestDispatchHandler_ListTasks(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewDispatchHandler(&mockDispatchService{}, &mockCertService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/dispatch/tasks?page=1&page_size=20", nil)

	svc.ListTasks(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestDispatchHandler_Reassign(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewDispatchHandler(&mockDispatchService{}, &mockCertService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"new_point_id":1,"note":"test"}`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/dispatch/tasks/123/reassign", strings.NewReader(body))
	c.Set("admin_id", uint64(999))
	c.Params = []gin.Param{{Key: "id", Value: "123"}}

	svc.Reassign(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestDispatchHandler_CarbonSummary(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewDispatchHandler(&mockDispatchService{}, &mockCertService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/dispatch/carbon-summary?from=2026-01-01&to=2026-12-31", nil)

	svc.CarbonSummary(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

type mockDispatchServiceWithError struct {
	mockDispatchService
	boardErr     error
	listTasksErr error
	reassignErr  error
	sumCarbonErr error
}

func (m *mockDispatchServiceWithError) Board(date string) ([]service.PointLoad, error) {
	if m.boardErr != nil {
		return nil, m.boardErr
	}
	return m.mockDispatchService.Board(date)
}

func (m *mockDispatchServiceWithError) ListTasks(page, pageSize int, status string) ([]model.DispatchTask, int64, error) {
	if m.listTasksErr != nil {
		return nil, 0, m.listTasksErr
	}
	return m.mockDispatchService.ListTasks(page, pageSize, status)
}

func (m *mockDispatchServiceWithError) IsCandidate(pointID uint64, lat, lng, weight float64, material string) (bool, error) {
	return m.mockDispatchService.IsCandidate(pointID, lat, lng, weight, material)
}

func (m *mockDispatchServiceWithError) Reassign(taskID, newPointID, operatorID uint64, note string) (*model.DispatchTask, error) {
	if m.reassignErr != nil {
		return nil, m.reassignErr
	}
	return m.mockDispatchService.Reassign(taskID, newPointID, operatorID, note)
}

func (m *mockDispatchServiceWithError) SumSavedCarbon(from, to string) (float64, error) {
	if m.sumCarbonErr != nil {
		return 0, m.sumCarbonErr
	}
	return m.mockDispatchService.SumSavedCarbon(from, to)
}

type mockCertServiceWithError struct {
	mockCertService
	issueTeamErr error
}

func (m *mockCertServiceWithError) IssueTeamCarbon(carbonKg float64, operatorID uint64) (*model.CertRecord, error) {
	if m.issueTeamErr != nil {
		return nil, m.issueTeamErr
	}
	return m.mockCertService.IssueTeamCarbon(carbonKg, operatorID)
}

func TestDispatchHandler_Board_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewDispatchHandler(&mockDispatchServiceWithError{boardErr: assert.AnError}, &mockCertService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/dispatch/board", nil)

	svc.Board(c)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestDispatchHandler_ListTasks_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewDispatchHandler(&mockDispatchServiceWithError{listTasksErr: assert.AnError}, &mockCertService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/dispatch/tasks", nil)

	svc.ListTasks(c)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestDispatchHandler_Reassign_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewDispatchHandler(&mockDispatchServiceWithError{reassignErr: assert.AnError}, &mockCertService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"new_point_id":1,"note":"test"}`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/dispatch/tasks/123/reassign", strings.NewReader(body))
	c.Set("admin_id", uint64(999))
	c.Params = []gin.Param{{Key: "id", Value: "123"}}

	svc.Reassign(c)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestDispatchHandler_CarbonSummary_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewDispatchHandler(&mockDispatchServiceWithError{sumCarbonErr: assert.AnError}, &mockCertService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/dispatch/carbon-summary", nil)

	svc.CarbonSummary(c)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestDispatchHandler_IssueTeamCert_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewDispatchHandler(&mockDispatchServiceWithError{sumCarbonErr: assert.AnError}, &mockCertService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/dispatch/certificates/team", nil)
	c.Set("admin_id", uint64(999))

	svc.IssueTeamCert(c)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestDispatchHandler_IssueTeamCert_InvalidBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewDispatchHandler(&mockDispatchService{}, &mockCertServiceWithError{issueTeamErr: assert.AnError})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/dispatch/certificates/team", strings.NewReader("invalid json"))
	c.Set("admin_id", uint64(999))

	svc.IssueTeamCert(c)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}
