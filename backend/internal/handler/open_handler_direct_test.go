package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/service"
	"strings"
)

// mockOpenTeamService is a small team-service mock used only by open-handler
// direct tests. It lives here (package handler) so it can be paired with
// OpenHandler's unexported fields via NewOpenHandler.
type mockOpenTeamService struct {
	leaderboard []service.TeamLeaderboardEntry
	err         error
}

func (m *mockOpenTeamService) GetTeamLeaderboard(_ /*scope*/, _ /*metric*/ string, _ /*limit*/ int, _ /*force*/ bool) ([]service.TeamLeaderboardEntry, error) {
	return m.leaderboard, m.err
}
func (m *mockOpenTeamService) GetMyTeam(_ uint64) (*service.MyTeamResponse, error) { return nil, nil }
func (m *mockOpenTeamService) GetTeamMembers(_ uint64, _ uint64) (*service.TeamMemberList, error) {
	return nil, nil
}
func (m *mockOpenTeamService) JoinByInviteCode(_ uint64, _ string) (*model.Team, error) {
	return nil, nil
}
func (m *mockOpenTeamService) CreateTeam(_ string, _ string, _ uint64, _ string) (*model.Team, error) {
	return nil, nil
}
func (m *mockOpenTeamService) UpdateTeam(_ uint64, _ map[string]any) error { return nil }
func (m *mockOpenTeamService) DeactivateTeam(_ uint64) error               { return nil }
func (m *mockOpenTeamService) SetCaptain(_ uint64, _ uint64) error         { return nil }
func (m *mockOpenTeamService) RemoveMember(_ uint64, _ uint64) error       { return nil }
func (m *mockOpenTeamService) ListAdminTeams(_ dto.ListQuery) ([]service.TeamAdminRow, int64, error) {
	return nil, 0, nil
}
func (m *mockOpenTeamService) TierOf(_ int, _ int) string { return "" }
func (m *mockOpenTeamService) GetTeam(_ uint64) (*model.Team, error) {
	return nil, nil
}
func (m *mockOpenTeamService) GetLeagueLeaderboard(_ *uint64, _, _ string, _ int, _ bool) (*service.LeagueResult, error) {
	return nil, nil
}
func (m *mockOpenTeamService) InvalidateLeaderboards() {}
func (m *mockOpenTeamService) GetTeamGoalView(_ uint64) (*service.TeamGoalView, error) {
	return &service.TeamGoalView{Configured: false}, nil
}

// mockOpenCertService is a cert-service mock for direct handler tests.
type mockOpenCertService struct {
	publicView *service.CarbonPublicView
	viewErr    error
	verify     *service.CertVerifyResult
	verifyErr  error
	chain      *service.ChainVerifyResult
	chainErr   error
	checkpoint *service.ChainCheckpoint
	cpErr      error
	merkle     *service.MerkleRootResult
	merkleErr  error
}

func (m *mockOpenCertService) GetPublicView(_ /*userID*/, _ /*teamID*/ uint64) (*service.CarbonPublicView, error) {
	return m.publicView, m.viewErr
}
func (m *mockOpenCertService) IssueCert(_ uint64, _ service.IssueCertReq) (*model.CertRecord, error) {
	return nil, nil
}
func (m *mockOpenCertService) IssueTeamCarbon(_ float64, _ uint64) (*model.CertRecord, error) {
	return nil, nil
}
func (m *mockOpenCertService) GetByCertNo(_ string) (*model.CertRecord, error) {
	return nil, nil
}
func (m *mockOpenCertService) ListMine(_ uint64) ([]model.CertRecord, error) {
	return nil, nil
}
func (m *mockOpenCertService) VerifyCert(_ string) (*service.CertVerifyResult, error) {
	return m.verify, m.verifyErr
}
func (m *mockOpenCertService) VerifyChain() (*service.ChainVerifyResult, error) {
	return m.chain, m.chainErr
}
func (m *mockOpenCertService) Checkpoint() (*service.ChainCheckpoint, error) {
	return m.checkpoint, m.cpErr
}
func (m *mockOpenCertService) MerkleRoot() (*service.MerkleRootResult, error) {
	return m.merkle, m.merkleErr
}

// ===== helpers =====

func newOpenHandler(t *testing.T) *OpenHandler {
	t.Helper()
	return NewOpenHandler(&mockOpenTeamService{}, &mockOpenCertService{})
}

func callHandler(t *testing.T, h *OpenHandler, path string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	// Strip query string for matching, but keep it on the request URL.
	rawPath := path
	if idx := strings.Index(path, "?"); idx >= 0 {
		rawPath = path[:idx]
	}
	c.Request = httptest.NewRequest(http.MethodGet, path, nil)

	// Match the path to the right handler method.
	switch {
	case strings.HasPrefix(rawPath, "/api/v1/open/carbon/"):
		userID := strings.TrimPrefix(rawPath, "/api/v1/open/carbon/")
		c.Params = []gin.Param{{Key: "user_id", Value: userID}}
		h.UserCarbon(c)
	case strings.HasPrefix(rawPath, "/api/v1/open/cert/verify/"):
		certNo := strings.TrimPrefix(rawPath, "/api/v1/open/cert/verify/")
		c.Params = []gin.Param{{Key: "cert_no", Value: certNo}}
		h.VerifyCert(c)
	case rawPath == "/api/v1/open/cert/chain/verify":
		h.VerifyChain(c)
	case rawPath == "/api/v1/open/cert/chain/checkpoint":
		h.Checkpoint(c)
	case rawPath == "/api/v1/open/cert/chain/merkle":
		h.MerkleRoot(c)
	default:
		t.Fatalf("unrecognized path: %s", path)
	}
	return w
}

// ===== UserCarbon =====

func TestUserCarbon_InvalidUserID(t *testing.T) {
	h := newOpenHandler(t)
	w := callHandler(t, h, "/api/v1/open/carbon/abc")
	require.Equal(t, http.StatusBadRequest, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Equal(t, float64(400), resp["code"])
}

func TestUserCarbon_ServiceError(t *testing.T) {
	cs := &mockOpenCertService{viewErr: errors.New("db down")}
	h := NewOpenHandler(&mockOpenTeamService{}, cs)
	w := callHandler(t, h, "/api/v1/open/carbon/1")
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestUserCarbon_Success(t *testing.T) {
	cs := &mockOpenCertService{
		publicView: &service.CarbonPublicView{
			TotalCarbonReductionKg: 42.5,
			TotalRecycledKg:        100,
			CyclesCompleted:        10,
			BadgeLevel:             "GOLD",
			LevelProgress:          80,
			Points:                 5000,
			LastUpdated:            time.Now(),
		},
	}
	h := NewOpenHandler(&mockOpenTeamService{}, cs)
	w := callHandler(t, h, "/api/v1/open/carbon/1")
	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data, ok := resp["data"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, 42.5, data["total_carbon_reduction_kg"])
	require.Equal(t, 100.0, data["total_recycled_kg"])
	require.Equal(t, float64(10), data["cycles_completed"])
	require.Equal(t, "GOLD", data["badge_level"])
	require.Equal(t, float64(5000), data["points"])
}

func TestUserCarbon_TeamAggregation(t *testing.T) {
	cs := &mockOpenCertService{
		publicView: &service.CarbonPublicView{
			TotalCarbonReductionKg: 50.0,
			Points:                 0,
		},
	}
	h := NewOpenHandler(&mockOpenTeamService{}, cs)
	w := callHandler(t, h, "/api/v1/open/carbon/1?team_id=5")
	require.Equal(t, http.StatusOK, w.Code)
}

// ===== VerifyCert =====

func TestVerifyCert_MissingCertNo(t *testing.T) {
	h := newOpenHandler(t)
	w := callHandler(t, h, "/api/v1/open/cert/verify/")
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestVerifyCert_ServiceError(t *testing.T) {
	cs := &mockOpenCertService{verifyErr: errors.New("db error")}
	h := NewOpenHandler(&mockOpenTeamService{}, cs)
	w := callHandler(t, h, "/api/v1/open/cert/verify/CERT-001")
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestVerifyCert_Success(t *testing.T) {
	cs := &mockOpenCertService{
		verify: &service.CertVerifyResult{
			SubjectType:  "USER",
			CarbonKg:     86.4,
			Verified:     true,
			ContentMatch: true,
			SealValid:    true,
			SealAlgo:     "HMAC-SHA256-CHAIN-V1/k1",
			Note:         "all good",
		},
	}
	h := NewOpenHandler(&mockOpenTeamService{}, cs)
	w := callHandler(t, h, "/api/v1/open/cert/verify/CERT-001")
	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data, ok := resp["data"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, true, data["verified"])
	require.Equal(t, "USER", data["subject_type"])
	require.Equal(t, 86.4, data["carbon_kg"])
}

// ===== VerifyChain =====

func TestVerifyChain_ServiceError(t *testing.T) {
	cs := &mockOpenCertService{chainErr: errors.New("chain error")}
	h := NewOpenHandler(&mockOpenTeamService{}, cs)
	w := callHandler(t, h, "/api/v1/open/cert/chain/verify")
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestVerifyChain_Success(t *testing.T) {
	cs := &mockOpenCertService{
		chain: &service.ChainVerifyResult{
			Algo:          "HMAC-SHA256-CHAIN-V1/k1",
			Sealed:        5,
			LinksIntact:   true,
			ContentsMatch: true,
			SealsValid:    true,
			SealsChecked:  true,
			HeadSeq:       5,
			HeadSeal:      "abc123",
			Note:          "chain intact",
		},
	}
	h := NewOpenHandler(&mockOpenTeamService{}, cs)
	w := callHandler(t, h, "/api/v1/open/cert/chain/verify")
	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data, ok := resp["data"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, true, data["links_intact"])
	require.Equal(t, true, data["seals_valid"])
	require.Equal(t, float64(5), data["head_seq"])
}

// ===== Checkpoint =====

func TestCheckpoint_ServiceError(t *testing.T) {
	cs := &mockOpenCertService{cpErr: errors.New("cp error")}
	h := NewOpenHandler(&mockOpenTeamService{}, cs)
	w := callHandler(t, h, "/api/v1/open/cert/chain/checkpoint")
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestCheckpoint_Success(t *testing.T) {
	cs := &mockOpenCertService{
		checkpoint: &service.ChainCheckpoint{
			Algo:     "HMAC-SHA256-CHAIN-V1/k1",
			HeadSeq:  10,
			HeadSeal: "sealhex",
			Sealed:   10,
			Unsealed: 2,
			Note:     "公示到平台之外",
		},
	}
	h := NewOpenHandler(&mockOpenTeamService{}, cs)
	w := callHandler(t, h, "/api/v1/open/cert/chain/checkpoint")
	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data, ok := resp["data"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, float64(10), data["head_seq"])
	require.Equal(t, "sealhex", data["head_seal"])
	require.Equal(t, float64(10), data["sealed"])
	require.Contains(t, data["note"], "平台之外")
}

// ===== MerkleRoot =====

func TestMerkleRoot_ServiceError(t *testing.T) {
	cs := &mockOpenCertService{merkleErr: errors.New("merkle error")}
	h := NewOpenHandler(&mockOpenTeamService{}, cs)
	w := callHandler(t, h, "/api/v1/open/cert/chain/merkle")
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestMerkleRoot_EmptyChain(t *testing.T) {
	cs := &mockOpenCertService{
		merkle: &service.MerkleRootResult{
			Algo:   "NONE",
			Root:   "",
			Sealed: 0,
			Note:   "暂无",
		},
	}
	h := NewOpenHandler(&mockOpenTeamService{}, cs)
	w := callHandler(t, h, "/api/v1/open/cert/chain/merkle")
	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data, ok := resp["data"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "", data["root"])
	require.Equal(t, float64(0), data["sealed"])
}

func TestMerkleRoot_Success(t *testing.T) {
	cs := &mockOpenCertService{
		merkle: &service.MerkleRootResult{
			Algo:   "HMAC-SHA256-CHAIN-V1/k1",
			Root:   "deadbeef...",
			Sealed: 4,
			Note:   "log n",
		},
	}
	h := NewOpenHandler(&mockOpenTeamService{}, cs)
	w := callHandler(t, h, "/api/v1/open/cert/chain/merkle")
	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data, ok := resp["data"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "deadbeef...", data["root"])
	require.Equal(t, float64(4), data["sealed"])
	require.Contains(t, data["note"], "log n")
}
