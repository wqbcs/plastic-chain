package handler

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/stretchr/testify/assert"
)

// ---- mock satisfaction service ----

type mockSatisfactionService struct {
	submitRow       *model.SatisfactionSurvey
	submitErr       error
	canSubmitResult bool
	canSubmitErr    error
	aggregateResult service.SatisfactionAggregate
	aggregateErr    error
}

func (m *mockSatisfactionService) Submit(_ uint64, _ service.SatisfactionSubmitRequest) (*model.SatisfactionSurvey, error) {
	return m.submitRow, m.submitErr
}
func (m *mockSatisfactionService) CanSubmit(_ uint64) (bool, error) {
	return m.canSubmitResult, m.canSubmitErr
}
func (m *mockSatisfactionService) Aggregate(_ string) (service.SatisfactionAggregate, error) {
	return m.aggregateResult, m.aggregateErr
}

func newSatHandler(m *mockSatisfactionService) *SatisfactionHandler {
	return &SatisfactionHandler{svc: m}
}

func setSATCtx(c *gin.Context, id uint64) {
	c.Set("user_id", id)
	c.Set("role", "user")
}

// ---- tests ----

func TestSatisfaction_Submit_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockSatisfactionService{submitRow: &model.SatisfactionSurvey{ID: 1}}
	h := newSatHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/satisfaction/submit",
		bytes.NewReader([]byte(`{"nps_score":8,"csat_score":4}`)))
	c.Request.Header.Set("Content-Type", "application/json")
	setSATCtx(c, 1)
	h.Submit(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSatisfaction_Submit_NoAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockSatisfactionService{}
	h := newSatHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/satisfaction/submit",
		bytes.NewReader([]byte(`{"nps_score":8}`)))
	c.Request.Header.Set("Content-Type", "application/json")
	h.Submit(c)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestSatisfaction_Submit_Throttled(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockSatisfactionService{submitErr: service.ErrSatisfactionThrottled}
	h := newSatHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/satisfaction/submit",
		bytes.NewReader([]byte(`{"nps_score":8}`)))
	c.Request.Header.Set("Content-Type", "application/json")
	setSATCtx(c, 1)
	h.Submit(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "throttled")
}

func TestSatisfaction_Submit_Invalid(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockSatisfactionService{submitErr: service.ErrSatisfactionInvalid}
	h := newSatHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/satisfaction/submit",
		bytes.NewReader([]byte(`{"nps_score":8}`)))
	c.Request.Header.Set("Content-Type", "application/json")
	setSATCtx(c, 1)
	h.Submit(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestSatisfaction_Submit_BadJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockSatisfactionService{}
	h := newSatHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/satisfaction/submit",
		bytes.NewReader([]byte(`{invalid`)))
	c.Request.Header.Set("Content-Type", "application/json")
	setSATCtx(c, 1)
	h.Submit(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestSatisfaction_CanSubmit_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockSatisfactionService{canSubmitResult: true}
	h := newSatHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/satisfaction/can-submit", nil)
	setSATCtx(c, 1)
	h.CanSubmit(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSatisfaction_CanSubmit_NoAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockSatisfactionService{}
	h := newSatHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/satisfaction/can-submit", nil)
	h.CanSubmit(c)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestSatisfaction_Aggregate_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockSatisfactionService{
		aggregateResult: service.SatisfactionAggregate{},
	}
	h := newSatHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/satisfaction/aggregate?scope=global", nil)
	setSATCtx(c, 1)
	h.Aggregate(c)
	assert.Equal(t, http.StatusOK, w.Code)
}
