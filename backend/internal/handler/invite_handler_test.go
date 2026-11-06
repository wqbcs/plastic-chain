package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/stretchr/testify/assert"
)

type mockInviteService struct{}

func (m *mockInviteService) BindInvite(inviteeID uint64, code string) error { return nil }
func (m *mockInviteService) RewardInviterIfFirstOrder(userID uint64) error  { return nil }
func (m *mockInviteService) GetInviteStats(userID uint64) (*service.InviteStats, error) {
	return &service.InviteStats{}, nil
}
func (m *mockInviteService) ListInvitees(userID uint64, limit int) ([]repository.InviteeSummary, error) {
	return nil, nil
}

func TestInviteHandler_BindInvite(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewInviteHandler(&mockInviteService{})
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/invite/bind", strings.NewReader(`{"invite_code":"TEST123"}`))
	c.Set("user_id", uint64(1))
	h.BindInvite(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestInviteHandler_BindInvite_NoAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewInviteHandler(&mockInviteService{})
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/invite/bind", strings.NewReader(`{"invite_code":"TEST123"}`))
	h.BindInvite(c)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestInviteHandler_GetStats(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewInviteHandler(&mockInviteService{})
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/invite/stats", nil)
	c.Set("user_id", uint64(1))
	h.GetStats(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestInviteHandler_GetStats_NoAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewInviteHandler(&mockInviteService{})
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/invite/stats", nil)
	h.GetStats(c)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}
