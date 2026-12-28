package handler

import (
	"encoding/json"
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
	getTopErr  error
	getRankErr error
	rank       int64
	score      float64
	entries    []service.LeaderboardEntry
}

func (m *mockLeaderboardService) GetTop(metric string, limit int) ([]service.LeaderboardEntry, error) {
	if m.getTopErr != nil {
		return nil, m.getTopErr
	}
	if m.entries != nil {
		return m.entries, nil
	}
	return []service.LeaderboardEntry{}, nil
}

func (m *mockLeaderboardService) GetRank(userID uint64, metric string) (int64, float64, error) {
	if m.getRankErr != nil {
		return 0, 0, m.getRankErr
	}
	if m.rank != 0 {
		return m.rank, m.score, nil
	}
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

// 登录用户即便不在前 N 里，也必须拿到自己的名次：
// 否则榜页只剩「别人的排名」，「排行榜前十」这类徽章无法自证。
func TestSocialHandler_Leaderboard_IncludesMeForLoggedInUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	lb := &mockLeaderboardService{
		entries: []service.LeaderboardEntry{{Rank: 1, UserID: 9, Nickname: "别人", Score: 480}},
		rank:    9,
		score:   90,
	}
	svc := NewSocialHandler(lb, &mockChallengeService{}, &mockBadgeService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/leaderboard?metric=points", nil)
	c.Set("user_id", uint64(68))

	svc.Leaderboard(c)

	assert.Equal(t, http.StatusOK, w.Code)
	var body struct {
		Data struct {
			Me *struct {
				Rank  int64   `json:"rank"`
				Score float64 `json:"score"`
				InTop bool    `json:"in_top"`
			} `json:"me"`
		} `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.NotNil(t, body.Data.Me)
	assert.Equal(t, int64(9), body.Data.Me.Rank)
	assert.Equal(t, 90.0, body.Data.Me.Score)
	// 前 N 里没有自己 → in_top 必须是 false，前端据此决定是否补一行「我的排名」。
	assert.False(t, body.Data.Me.InTop)
}

// 已在前 N 里的用户不该再补一条重复行。
func TestSocialHandler_Leaderboard_MeInTop(t *testing.T) {
	gin.SetMode(gin.TestMode)
	lb := &mockLeaderboardService{
		entries: []service.LeaderboardEntry{{Rank: 1, UserID: 68, Nickname: "我", Score: 480}},
		rank:    1,
		score:   480,
	}
	svc := NewSocialHandler(lb, &mockChallengeService{}, &mockBadgeService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/leaderboard?metric=points", nil)
	c.Set("user_id", uint64(68))

	svc.Leaderboard(c)

	var body struct {
		Data struct {
			Me *struct {
				InTop bool `json:"in_top"`
			} `json:"me"`
		} `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.NotNil(t, body.Data.Me)
	assert.True(t, body.Data.Me.InTop)
}

// 匿名用户没有「我」：不能凭空造一个 rank 0 / score 0 的假行。
func TestSocialHandler_Leaderboard_NoMeForAnonymous(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewSocialHandler(&mockLeaderboardService{}, &mockChallengeService{}, &mockBadgeService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/leaderboard?metric=points", nil)

	svc.Leaderboard(c)

	assert.Equal(t, http.StatusOK, w.Code)
	var body struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	_, hasMe := body.Data["me"]
	assert.False(t, hasMe)
}

// 名次算不出来时不能把整张榜打成 500 —— me 只是锦上添花。
func TestSocialHandler_Leaderboard_RankErrorKeepsBoard(t *testing.T) {
	gin.SetMode(gin.TestMode)
	lb := &mockLeaderboardService{
		entries:    []service.LeaderboardEntry{{Rank: 1, UserID: 9, Nickname: "别人", Score: 480}},
		getRankErr: fmt.Errorf("rank boom"),
	}
	svc := NewSocialHandler(lb, &mockChallengeService{}, &mockBadgeService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/leaderboard?metric=points", nil)
	c.Set("user_id", uint64(68))

	svc.Leaderboard(c)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "别人")
	assert.NotContains(t, w.Body.String(), `"me"`)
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
