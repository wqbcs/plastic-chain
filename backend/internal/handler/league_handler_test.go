package handler_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/handler"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/stretchr/testify/require"
)

// mockTeamService implements service.TeamService for testing
type mockTeamService struct {
	leagueResult *service.LeagueResult
	leagueErr    error
}

func (m *mockTeamService) GetTeamLeaderboard(scope, metric string, limit int, force bool) ([]service.TeamLeaderboardEntry, error) {
	return nil, nil
}
func (m *mockTeamService) GetMyTeam(userID uint64) (*service.MyTeamResponse, error) {
	return nil, nil
}
func (m *mockTeamService) GetTeamMembers(teamID, currentUserID uint64) (*service.TeamMemberList, error) {
	return nil, nil
}
func (m *mockTeamService) JoinByInviteCode(userID uint64, code string) (*model.Team, error) {
	return nil, nil
}
func (m *mockTeamService) CreateTeam(name, typ string, captainUserID uint64, inviteCode string) (*model.Team, error) {
	return nil, nil
}
func (m *mockTeamService) UpdateTeam(id uint64, changes map[string]interface{}) error {
	return nil
}
func (m *mockTeamService) DeactivateTeam(id uint64) error {
	return nil
}
func (m *mockTeamService) SetCaptain(teamID, userID uint64) error {
	return nil
}
func (m *mockTeamService) RemoveMember(teamID, userID uint64) error {
	return nil
}
func (m *mockTeamService) ListAdminTeams(q dto.ListQuery) ([]service.TeamAdminRow, int64, error) {
	return nil, 0, nil
}
func (m *mockTeamService) TierOf(rank, total int) string {
	return ""
}
func (m *mockTeamService) GetTeam(id uint64) (*model.Team, error) {
	return nil, nil
}
func (m *mockTeamService) GetLeagueLeaderboard(orgID *uint64, scope, metric string, limit int, force bool) (*service.LeagueResult, error) {
	return m.leagueResult, m.leagueErr
}
func (m *mockTeamService) InvalidateLeaderboards() {}
func (m *mockTeamService) GetTeamGoalView(_ uint64) (*service.TeamGoalView, error) {
	return &service.TeamGoalView{Configured: false}, nil
}

func TestLeagueGetLeague_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockTeamService{
		leagueResult: &service.LeagueResult{
			Scope:  "all",
			Metric: "carbon",
			Entries: []service.LeagueEntry{
				{OrgID: 1, Score: 100.0},
				{OrgID: 2, Score: 80.0},
			},
		},
	}
	h := handler.NewLeagueHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/league?scope=all&metric=carbon&limit=10", nil)
	h.GetLeague(c)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestLeagueGetLeague_WithOrgID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockTeamService{
		leagueResult: &service.LeagueResult{
			OrgID:   func() *int64 { i := int64(42); return &i }(),
			Scope:   "org",
			Metric:  "carbon",
			Entries: []service.LeagueEntry{{OrgID: 1, Score: 50.0}},
		},
	}
	h := handler.NewLeagueHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/league?organization_id=42&scope=all&metric=carbon", nil)
	h.GetLeague(c)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestLeagueGetLeague_InvalidOrgID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockTeamService{}
	h := handler.NewLeagueHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/league?organization_id=abc", nil)
	h.GetLeague(c)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestLeagueGetLeague_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockTeamService{
		leagueErr: http.ErrMissingFile,
	}
	h := handler.NewLeagueHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/league", nil)
	h.GetLeague(c)

	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestLeagueGetLeague_DefaultLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockTeamService{
		leagueResult: &service.LeagueResult{},
	}
	h := handler.NewLeagueHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/league", nil)
	h.GetLeague(c)

	require.Equal(t, http.StatusOK, w.Code)
}

func TestLeagueGetLeague_ZeroLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockTeamService{
		leagueResult: &service.LeagueResult{},
	}
	h := handler.NewLeagueHandler(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/league?limit=0", nil)
	h.GetLeague(c)

	require.Equal(t, http.StatusOK, w.Code)
}
