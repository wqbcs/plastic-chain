package handler

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/stretchr/testify/assert"
)

// ---- minimal mock: only handler-called interface methods ----

type mockTeamService struct {
	leaderboard    []service.TeamLeaderboardEntry
	leaderboardErr error
	myTeam         *service.MyTeamResponse
	myTeamErr      error
	members        *service.TeamMemberList
	membersErr     error
	joinTeam       *model.Team
	joinTeamErr    error
	createTeam     *model.Team
	createTeamErr  error
	updateTeamErr  error
	getTeam        *model.Team
	getTeamErr     error
	deactivateErr  error
	listTeams      []service.TeamAdminRow
	listTeamsTotal int64
	listTeamsErr   error
	goalView       *service.TeamGoalView
	goalViewErr    error
}

func (m *mockTeamService) GetTeamLeaderboard(_, _ string, _ int, _ bool) ([]service.TeamLeaderboardEntry, error) {
	return m.leaderboard, m.leaderboardErr
}
func (m *mockTeamService) GetMyTeam(_ uint64) (*service.MyTeamResponse, error) {
	return m.myTeam, m.myTeamErr
}
func (m *mockTeamService) GetTeamMembers(_, _ uint64) (*service.TeamMemberList, error) {
	return m.members, m.membersErr
}
func (m *mockTeamService) JoinByInviteCode(_ uint64, _ string) (*model.Team, error) {
	return m.joinTeam, m.joinTeamErr
}
func (m *mockTeamService) CreateTeam(_, _ string, _ uint64, _ string) (*model.Team, error) {
	return m.createTeam, m.createTeamErr
}
func (m *mockTeamService) UpdateTeam(_ uint64, _ map[string]interface{}) error {
	return m.updateTeamErr
}
func (m *mockTeamService) DeactivateTeam(_ uint64) error {
	return m.deactivateErr
}
func (m *mockTeamService) ListAdminTeams(_ dto.ListQuery) ([]service.TeamAdminRow, int64, error) {
	return m.listTeams, m.listTeamsTotal, m.listTeamsErr
}
func (m *mockTeamService) GetTeam(_ uint64) (*model.Team, error) {
	return m.getTeam, m.getTeamErr
}
func (m *mockTeamService) SetCaptain(_, _ uint64) error   { return nil }
func (m *mockTeamService) RemoveMember(_, _ uint64) error { return nil }
func (m *mockTeamService) TierOf(_, _ int) string         { return "S" }
func (m *mockTeamService) GetLeagueLeaderboard(_ *uint64, _, _ string, _ int, _ bool) (*service.LeagueResult, error) {
	return nil, nil
}
func (m *mockTeamService) InvalidateLeaderboards() {}
func (m *mockTeamService) GetTeamGoalView(_ uint64) (*service.TeamGoalView, error) {
	if m.goalViewErr != nil {
		return nil, m.goalViewErr
	}
	if m.goalView != nil {
		return m.goalView, nil
	}
	return &service.TeamGoalView{Configured: false}, nil
}

func newTeamHandler(m *mockTeamService) *TeamHandler {
	return &TeamHandler{teamService: m}
}

func setCtx(c *gin.Context, userID uint64, role string) {
	c.Set("user_id", userID)
	c.Set("role", role)
}

// ---- handleTeamError tests ----

func TestHandleTeamError_NotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	handleTeamError(c, errcode.ErrNotFound)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestHandleTeamError_AlreadyInTeam(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	handleTeamError(c, errcode.ErrAlreadyInTeam)
	assert.Equal(t, http.StatusConflict, w.Code)
}

func TestHandleTeamError_InviteCodeInvalid(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	handleTeamError(c, errcode.ErrInviteCodeInvalid)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestHandleTeamError_InvalidParam(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	handleTeamError(c, errcode.ErrInvalidParam)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestHandleTeamError_Default(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	handleTeamError(c, http.ErrMissingFile)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

// ---- parseID tests ----

func TestParseID_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/teams/42/members", nil)
	c.Params = gin.Params{{Key: "id", Value: "42"}}
	id, ok := parseID(c, "id")
	assert.True(t, ok)
	assert.Equal(t, uint64(42), id)
}

func TestParseID_Invalid(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/teams/abc/members", nil)
	c.Params = gin.Params{{Key: "id", Value: "abc"}}
	_, ok := parseID(c, "id")
	assert.False(t, ok)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// ---- TeamLeaderboard tests ----

func TestTeamLeaderboard_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{
		leaderboard: []service.TeamLeaderboardEntry{{Rank: 1, TeamID: 1, TeamName: "T1"}},
	}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/leaderboard/team?scope=all&metric=carbon", nil)
	setCtx(c, 1, "admin")
	h.TeamLeaderboard(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestMyTeam_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{myTeam: &service.MyTeamResponse{TeamID: 1, Role: "captain"}}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/teams/mine", nil)
	setCtx(c, 1, "user")
	h.MyTeam(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestMyTeam_NoAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/teams/mine", nil)
	h.MyTeam(c)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestJoinTeam_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{joinTeam: &model.Team{ID: 1, Name: "T1"}}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/teams/join", bytes.NewReader([]byte(`{"invite_code":"ABC123"}`)))
	c.Request.Header.Set("Content-Type", "application/json")
	setCtx(c, 1, "user")
	h.JoinTeam(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestJoinTeam_MissingInviteCode(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/teams/join", bytes.NewReader([]byte(`{}`)))
	c.Request.Header.Set("Content-Type", "application/json")
	setCtx(c, 1, "user")
	h.JoinTeam(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestJoinTeam_NoAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/teams/join", bytes.NewReader([]byte(`{"invite_code":"X"}`)))
	c.Request.Header.Set("Content-Type", "application/json")
	h.JoinTeam(c)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestJoinTeam_AlreadyInTeam(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{joinTeamErr: errcode.ErrAlreadyInTeam}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/teams/join", bytes.NewReader([]byte(`{"invite_code":"X"}`)))
	c.Request.Header.Set("Content-Type", "application/json")
	setCtx(c, 1, "user")
	h.JoinTeam(c)
	assert.Equal(t, http.StatusConflict, w.Code)
}

func TestTeamMembers_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{
		members: &service.TeamMemberList{TeamID: 1, Members: []service.TeamMemberEntry{{UserID: 1, Nickname: "u1"}}},
	}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/teams/1/members", nil)
	c.Params = gin.Params{{Key: "id", Value: "1"}}
	setCtx(c, 1, "user")
	h.TeamMembers(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestTeamMembers_BadID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/teams/abc/members", nil)
	c.Params = gin.Params{{Key: "id", Value: "abc"}}
	setCtx(c, 1, "user")
	h.TeamMembers(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestTeamGoal_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	view := &service.TeamGoalView{TeamID: 1, Configured: true}
	m := &mockTeamService{goalView: view}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/teams/1/goal", nil)
	c.Params = gin.Params{{Key: "id", Value: "1"}}
	setCtx(c, 1, "user")
	h.TeamGoal(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestTeamGoal_BadID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/teams/abc/goal", nil)
	c.Params = gin.Params{{Key: "id", Value: "abc"}}
	setCtx(c, 1, "user")
	h.TeamGoal(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestListTeams_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{
		listTeams:      []service.TeamAdminRow{{ID: 1, Name: "T1"}},
		listTeamsTotal: 1,
	}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/teams", nil)
	setCtx(c, 1, "admin")
	h.ListTeams(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestCreateTeam_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{createTeam: &model.Team{ID: 1, Name: "NewTeam"}}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/teams", bytes.NewReader([]byte(`{"name":"NewTeam","type":"CLASS"}`)))
	c.Request.Header.Set("Content-Type", "application/json")
	setCtx(c, 1, "admin")
	h.CreateTeam(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestCreateTeam_InvalidJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/teams", bytes.NewReader([]byte(`{invalid`)))
	c.Request.Header.Set("Content-Type", "application/json")
	setCtx(c, 1, "admin")
	h.CreateTeam(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUpdateTeam_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{getTeam: &model.Team{ID: 1, Name: "Updated"}}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/admin/teams/1", bytes.NewReader([]byte(`{"name":"Updated"}`)))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: "1"}}
	setCtx(c, 1, "admin")
	h.UpdateTeam(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestUpdateTeam_BadID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/admin/teams/abc", bytes.NewReader([]byte(`{"name":"X"}`)))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: "abc"}}
	setCtx(c, 1, "admin")
	h.UpdateTeam(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUpdateTeam_NotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{updateTeamErr: nil, getTeamErr: errcode.ErrNotFound}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/admin/teams/1", bytes.NewReader([]byte(`{"name":"X"}`)))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: "1"}}
	setCtx(c, 1, "admin")
	h.UpdateTeam(c)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestDeactivateTeam_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/teams/1/deactivate", nil)
	c.Params = gin.Params{{Key: "id", Value: "1"}}
	setCtx(c, 1, "admin")
	h.DeactivateTeam(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestAdminTeamMembers_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{
		members: &service.TeamMemberList{TeamID: 1, Members: []service.TeamMemberEntry{{UserID: 1}}},
	}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/teams/1/members", nil)
	c.Params = gin.Params{{Key: "id", Value: "1"}}
	setCtx(c, 1, "admin")
	h.AdminTeamMembers(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

// ---- Error path tests ----

func TestHandleTeamError_NotInTeam(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	handleTeamError(c, errcode.ErrNotInTeam)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestHandleTeamError_InviteCodeTaken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	handleTeamError(c, errcode.ErrTeamInviteCodeTaken)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestTeamLeaderboard_Error(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{leaderboardErr: errcode.ErrNotFound}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/leaderboard/team?scope=all&metric=carbon", nil)
	setCtx(c, 1, "admin")
	h.TeamLeaderboard(c)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestMyTeam_Error(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{myTeamErr: errcode.ErrNotFound}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/teams/mine", nil)
	setCtx(c, 1, "user")
	h.MyTeam(c)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestTeamMembers_Error(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{membersErr: errcode.ErrNotFound}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/teams/1/members", nil)
	c.Params = gin.Params{{Key: "id", Value: "1"}}
	setCtx(c, 1, "user")
	h.TeamMembers(c)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestListTeams_Error(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{listTeamsErr: errcode.ErrNotFound}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/teams", nil)
	setCtx(c, 1, "admin")
	h.ListTeams(c)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestCreateTeam_Error(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{createTeamErr: errcode.ErrInvalidParam}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/teams", bytes.NewReader([]byte(`{"name":"T","type":"CLASS"}`)))
	c.Request.Header.Set("Content-Type", "application/json")
	setCtx(c, 1, "admin")
	h.CreateTeam(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUpdateTeam_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{updateTeamErr: errcode.ErrNotFound}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/admin/teams/1", bytes.NewReader([]byte(`{"name":"X"}`)))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: "1"}}
	setCtx(c, 1, "admin")
	h.UpdateTeam(c)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestDeactivateTeam_Error(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{deactivateErr: errcode.ErrNotFound}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/teams/1/deactivate", nil)
	c.Params = gin.Params{{Key: "id", Value: "1"}}
	setCtx(c, 1, "admin")
	h.DeactivateTeam(c)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestAdminTeamMembers_Error(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &mockTeamService{membersErr: errcode.ErrNotFound}
	h := newTeamHandler(m)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/teams/1/members", nil)
	c.Params = gin.Params{{Key: "id", Value: "1"}}
	setCtx(c, 1, "admin")
	h.AdminTeamMembers(c)
	assert.Equal(t, http.StatusNotFound, w.Code)
}
