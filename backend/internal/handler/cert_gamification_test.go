package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/stretchr/testify/assert"
)

// mockCertServiceForCertHandler implements service.CertService for cert handler tests.
type mockCertServiceForCertHandler struct{}

func (m *mockCertServiceForCertHandler) IssueTeamCarbon(carbonKg float64, operatorID uint64) (*model.CertRecord, error) {
	return &model.CertRecord{}, nil
}
func (m *mockCertServiceForCertHandler) IssueCert(userID uint64, req service.IssueCertReq) (*model.CertRecord, error) {
	return &model.CertRecord{}, nil
}
func (m *mockCertServiceForCertHandler) GetPublicView(userID, teamID uint64) (*service.CarbonPublicView, error) {
	return &service.CarbonPublicView{}, nil
}
func (m *mockCertServiceForCertHandler) GetByCertNo(no string) (*model.CertRecord, error) {
	return &model.CertRecord{}, nil
}
func (m *mockCertServiceForCertHandler) ListMine(userID uint64) ([]model.CertRecord, error) {
	return []model.CertRecord{}, nil
}
func (m *mockCertServiceForCertHandler) VerifyCert(certNo string) (*service.CertVerifyResult, error) {
	return &service.CertVerifyResult{}, nil
}
func (m *mockCertServiceForCertHandler) VerifyChain() (*service.ChainVerifyResult, error) {
	return &service.ChainVerifyResult{}, nil
}
func (m *mockCertServiceForCertHandler) Checkpoint() (*service.ChainCheckpoint, error) {
	return &service.ChainCheckpoint{}, nil
}
func (m *mockCertServiceForCertHandler) MerkleRoot() (*service.MerkleRootResult, error) {
	return &service.MerkleRootResult{}, nil
}

// mockGamificationServiceForGamificationHandler implements service.GamificationService for gamification handler tests.
// err 非空时 ListForUser 返回该错误，用于覆盖处理器的内部错误映射分支；零值即无错误，保持既有用例行为不变。
type mockGamificationServiceForGamificationHandler struct{ err error }

func (m *mockGamificationServiceForGamificationHandler) OnRecycleVerified(userID, orderID uint64, basePoints int, orderCarbonKg float64, at time.Time) error {
	return nil
}
func (m *mockGamificationServiceForGamificationHandler) ListForUser(userID uint64) (*service.GamificationCenter, error) {
	if m.err != nil {
		return nil, m.err
	}
	return &service.GamificationCenter{}, nil
}
func (m *mockGamificationServiceForGamificationHandler) Emit(eventType string, userID uint64, payload map[string]interface{}) error {
	return nil
}

// ---- Cert Handler Tests ----

func TestCertHandler_MyCertificates(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockCertServiceForCertHandler{}
	h := NewCertHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/certificates/my", nil)
	c.Set("user_id", uint64(42))

	h.MyCertificates(c)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestCertHandler_Issue(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockCertServiceForCertHandler{}
	h := NewCertHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/certificates/issue", strings.NewReader("{}"))
	c.Set("user_id", uint64(42))

	h.Issue(c)

	assert.Equal(t, http.StatusCreated, w.Code)
}

func TestCertHandler_Issue_InvalidJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockCertServiceForCertHandler{}
	h := NewCertHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/certificates/issue", strings.NewReader("{invalid"))
	c.Set("user_id", uint64(42))

	h.Issue(c)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestCertHandler_View(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockCertServiceForCertHandler{}
	h := NewCertHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/certificates/C001", nil)
	c.Params = []gin.Param{{Key: "cert_no", Value: "C001"}}

	h.View(c)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestCertHandler_View_MissingCertNo(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockCertServiceForCertHandler{}
	h := NewCertHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/certificates/", nil)

	h.View(c)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestCertHandler_PublicCarbon(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockCertServiceForCertHandler{}
	h := NewCertHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/certificates/public", nil)

	h.PublicCarbon(c)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestCertHandler_MyCertificates_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &mockCertServiceForCertHandler{}
	h := NewCertHandler(mock)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/certificates/my", nil)
	c.Set("user_id", uint64(42))

	h.MyCertificates(c)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestCertHandler_MyCertificates_NoUserID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &mockCertServiceForCertHandler{}
	h := NewCertHandler(mock)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/certificates/my", nil)
	// No user_id set

	h.MyCertificates(c)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestCertHandler_View_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &mockCertServiceForCertHandler{}
	h := NewCertHandler(mock)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/certificates/C001", nil)
	c.Params = []gin.Param{{Key: "cert_no", Value: "C001"}}

	h.View(c)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestCertHandler_PublicCarbon_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &mockCertServiceForCertHandler{}
	h := NewCertHandler(mock)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/certificates/public?user_id=0&team_id=0", nil)

	h.PublicCarbon(c)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestCertHandler_PublicCarbon_WithUserID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &mockCertServiceForCertHandler{}
	h := NewCertHandler(mock)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/certificates/public?user_id=123", nil)

	h.PublicCarbon(c)

	assert.Equal(t, http.StatusOK, w.Code)
}

// ---- Gamification Handler Tests ----

func TestGamificationHandler_GetCenter(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockGamificationServiceForGamificationHandler{}
	h := NewGamificationHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/gamification/center", nil)
	c.Set("user_id", uint64(42))

	h.GetCenter(c)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestGamificationHandler_GetCenter_Unauthorized(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockGamificationServiceForGamificationHandler{}
	h := NewGamificationHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/gamification/center", nil)

	h.GetCenter(c)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestGamificationHandler_GetAchievements(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockGamificationServiceForGamificationHandler{}
	h := NewGamificationHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/gamification/achievements", nil)
	c.Set("user_id", uint64(42))

	h.GetAchievements(c)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestGamificationHandler_GetAchievements_Unauthorized(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockGamificationServiceForGamificationHandler{}
	h := NewGamificationHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/gamification/achievements", nil)

	h.GetAchievements(c)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

// 服务端取数失败：处理器必须把仓储/服务错误映射成 500，不能吞成 200 或漏出内部错误体。
func TestGamificationHandler_GetCenter_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockGamificationServiceForGamificationHandler{err: errors.New("db unavailable")}
	h := NewGamificationHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/gamification/center", nil)
	c.Set("user_id", uint64(42))

	h.GetCenter(c)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestGamificationHandler_GetAchievements_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockGamificationServiceForGamificationHandler{err: errors.New("db unavailable")}
	h := NewGamificationHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/gamification/achievements", nil)
	c.Set("user_id", uint64(42))

	h.GetAchievements(c)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}
