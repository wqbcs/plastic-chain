package handler

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
)

type mockLeaderboardService struct {
	getTopErr error
}

func (m *mockLeaderboardService) GetTop(metric string, limit int) ([]service.LeaderboardEntry, error) {
	if m.getTopErr != nil {
		return nil, m.getTopErr
	}
	return []service.LeaderboardEntry{}, nil
}

func (m *mockLeaderboardService) GetRank(userID uint64, metric string) (int64, float64, error) {
	return 1, 100.0, nil
}

type mockChallengeService struct {
	listErr        error
	getProgressErr error
}

func (m *mockChallengeService) ListActive() ([]model.Challenge, error) {
	if m.listErr != nil {
		return nil, m.listErr
	}
	return []model.Challenge{}, nil
}

func (m *mockChallengeService) GetProgress(userID uint64, challengeID uint64) (*service.ChallengeProgress, error) {
	if m.getProgressErr != nil {
		return nil, m.getProgressErr
	}
	return &service.ChallengeProgress{}, nil
}

type mockBadgeService struct {
	computeErr error
}

func (m *mockBadgeService) Compute(userID uint64) ([]service.Badge, error) {
	if m.computeErr != nil {
		return nil, m.computeErr
	}
	return []service.Badge{}, nil
}

func TestSocialHandler_Leaderboard(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewSocialHandler(&mockLeaderboardService{}, &mockChallengeService{}, &mockBadgeService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/social/leaderboard?metric=points&limit=10", nil)

	svc.Leaderboard(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSocialHandler_Leaderboard_DefaultLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewSocialHandler(&mockLeaderboardService{}, &mockChallengeService{}, &mockBadgeService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/social/leaderboard", nil)

	svc.Leaderboard(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSocialHandler_Challenges(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewSocialHandler(&mockLeaderboardService{}, &mockChallengeService{}, &mockBadgeService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/social/challenges", nil)

	svc.Challenges(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSocialHandler_ChallengeProgress(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewSocialHandler(&mockLeaderboardService{}, &mockChallengeService{}, &mockBadgeService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/social/challenges/123", nil)
	c.Set("user_id", uint64(1))
	c.Params = []gin.Param{{Key: "id", Value: "123"}}

	svc.ChallengeProgress(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSocialHandler_ChallengeProgress_BadID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewSocialHandler(&mockLeaderboardService{}, &mockChallengeService{}, &mockBadgeService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/social/challenges/abc", nil)
	c.Set("user_id", uint64(1))
	c.Params = []gin.Param{{Key: "id", Value: "abc"}}

	svc.ChallengeProgress(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestSocialHandler_ChallengeProgress_Unauthorized(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewSocialHandler(&mockLeaderboardService{}, &mockChallengeService{}, &mockBadgeService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/social/challenges/123", nil)
	c.Params = []gin.Param{{Key: "id", Value: "123"}}

	svc.ChallengeProgress(c)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestSocialHandler_Badges(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewSocialHandler(&mockLeaderboardService{}, &mockChallengeService{}, &mockBadgeService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/social/badges", nil)
	c.Set("user_id", uint64(1))

	svc.Badges(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestSocialHandler_Badges_Unauthorized(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewSocialHandler(&mockLeaderboardService{}, &mockChallengeService{}, &mockBadgeService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/social/badges", nil)

	svc.Badges(c)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

// ---- Error path tests ----

func TestSocialHandler_Leaderboard_Error(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &mockLeaderboardService{getTopErr: fmt.Errorf("leaderboard failed")}
	svc := NewSocialHandler(mock, &mockChallengeService{}, &mockBadgeService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/social/leaderboard", nil)

	svc.Leaderboard(c)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestSocialHandler_Challenges_Error(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &mockChallengeService{listErr: fmt.Errorf("list failed")}
	svc := NewSocialHandler(&mockLeaderboardService{}, mock, &mockBadgeService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/social/challenges", nil)

	svc.Challenges(c)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestSocialHandler_ChallengeProgress_Error(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &mockChallengeService{getProgressErr: fmt.Errorf("progress failed")}
	svc := NewSocialHandler(&mockLeaderboardService{}, mock, &mockBadgeService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/social/challenges/123", nil)
	c.Set("user_id", uint64(1))
	c.Params = []gin.Param{{Key: "id", Value: "123"}}

	svc.ChallengeProgress(c)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestSocialHandler_Badges_Error(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mock := &mockBadgeService{computeErr: fmt.Errorf("badges failed")}
	svc := NewSocialHandler(&mockLeaderboardService{}, &mockChallengeService{}, mock)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/social/badges", nil)
	c.Set("user_id", uint64(1))

	svc.Badges(c)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}
