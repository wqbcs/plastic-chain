package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/plastic-chain/backend/pkg/response"
)

// TeamHandler exposes team-leaderboard endpoints for the C-end app and the
// admin console (see docs/R11-team-leaderboard-ARCHITECTURE.md §3.5).
type TeamHandler struct {
	teamService service.TeamService
}

// NewTeamHandler builds a TeamHandler.
func NewTeamHandler(teamService service.TeamService) *TeamHandler {
	return &TeamHandler{teamService: teamService}
}

// TeamCreateRequest is the body for POST /admin/teams.
type TeamCreateRequest struct {
	Name          string `json:"name"`
	Type          string `json:"type"`
	CaptainUserID uint64 `json:"captain_user_id"`
	InviteCode    string `json:"invite_code"`
}

// TeamUpdateRequest is the body for PUT /admin/teams/:id.
type TeamUpdateRequest struct {
	Name          string `json:"name"`
	Type          string `json:"type"`
	CaptainUserID uint64 `json:"captain_user_id"`
	InviteCode    string `json:"invite_code"`
	Status        string `json:"status"`
}

// handleTeamError translates a service-layer error into the right envelope.
func handleTeamError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, errcode.ErrNotFound):
		response.NotFound(c, err.Error())
	case errors.Is(err, errcode.ErrNotInTeam):
		response.NotFound(c, err.Error())
	case errors.Is(err, errcode.ErrInviteCodeInvalid):
		response.NotFound(c, err.Error())
	case errors.Is(err, errcode.ErrAlreadyInTeam):
		response.Error(c, http.StatusConflict, err.Error())
	case errors.Is(err, errcode.ErrTeamInviteCodeTaken):
		response.BadRequest(c, err.Error())
	case errors.Is(err, errcode.ErrInvalidParam):
		response.BadRequest(c, err.Error())
	default:
		response.InternalError(c, "internal error")
	}
}

// parseID extracts a uint64 path parameter or replies 400 on failure.
func parseID(c *gin.Context, param string) (uint64, bool) {
	v, err := strconv.ParseUint(c.Param(param), 10, 64)
	if err != nil {
		response.BadRequest(c, "invalid "+param)
		return 0, false
	}
	return v, true
}

// ===== C-end endpoints =====

// TeamLeaderboard returns the team ranking for a scope/metric (§3.5).
//
//	GET /api/v1/leaderboard/team?scope=all|week|month|season&metric=carbon|points&limit=50&force=0|1
func (h *TeamHandler) TeamLeaderboard(c *gin.Context) {
	scope := c.DefaultQuery("scope", "all")
	metric := c.DefaultQuery("metric", "carbon")
	limit := 50
	if l := c.Query("limit"); l != "" {
		if v, err := strconv.Atoi(l); err == nil && v > 0 {
			limit = v
		}
	}
	force := c.Query("force") == "1"

	entries, err := h.teamService.GetTeamLeaderboard(scope, metric, limit, force)
	if err != nil {
		handleTeamError(c, err)
		return
	}
	response.Success(c, gin.H{
		"scope":   scope,
		"metric":  metric,
		"entries": entries,
	})
}

// MyTeam returns the caller's team (and its all-time carbon entry) or 404 if
// the caller has not joined any team (§3.5).
//
//	GET /api/v1/teams/mine
func (h *TeamHandler) MyTeam(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		response.Unauthorized(c, "unauthorized")
		return
	}
	resp, err := h.teamService.GetMyTeam(userID)
	if err != nil {
		handleTeamError(c, err)
		return
	}
	response.Success(c, resp)
}

// JoinTeam adds the caller to a team via an invite code (one-team-per-user).
//
//	POST /api/v1/teams/join  { "invite_code": "..." }
func (h *TeamHandler) JoinTeam(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		response.Unauthorized(c, "unauthorized")
		return
	}
	var req struct {
		InviteCode string `json:"invite_code"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.InviteCode == "" {
		response.BadRequest(c, "missing invite_code")
		return
	}
	team, err := h.teamService.JoinByInviteCode(userID, req.InviteCode)
	if err != nil {
		handleTeamError(c, err)
		return
	}
	response.Success(c, gin.H{
		"team": team,
		"role": "member",
	})
}

// TeamMembers returns the members of a team (§3.5).
//
//	GET /api/v1/teams/:id/members
func (h *TeamHandler) TeamMembers(c *gin.Context) {
	teamID, ok := parseID(c, "id")
	if !ok {
		return
	}
	currentUserID, _ := requireUserID(c)
	list, err := h.teamService.GetTeamMembers(teamID, currentUserID)
	if err != nil {
		handleTeamError(c, err)
		return
	}
	response.Success(c, list)
}

// TeamGoal returns the team's operator-set collective goal and its progress
// decision (F4). Nil-safe: when no goal is configured the payload carries
// configured=false with no progress (the team page stays up).
//
//	GET /api/v1/teams/:id/goal
func (h *TeamHandler) TeamGoal(c *gin.Context) {
	teamID, ok := parseID(c, "id")
	if !ok {
		return
	}
	view, err := h.teamService.GetTeamGoalView(teamID)
	if err != nil {
		handleTeamError(c, err)
		return
	}
	response.Success(c, view)
}

// ===== Admin endpoints =====

// ListTeams returns the (paginated) admin team-management list (§3.5).
//
//	GET /api/v1/admin/teams?type=&status=&keyword=&page=&page_size=&order_by=&order_dir=
func (h *TeamHandler) ListTeams(c *gin.Context) {
	q := dto.ParseListQuery(c)
	rows, total, err := h.teamService.ListAdminTeams(q)
	if err != nil {
		handleTeamError(c, err)
		return
	}
	response.Success(c, gin.H{
		"total": total,
		"teams": rows,
	})
}

// CreateTeam creates a team (and optionally adds a designated captain).
//
//	POST /api/v1/admin/teams  TeamCreateRequest
func (h *TeamHandler) CreateTeam(c *gin.Context) {
	var req TeamCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	team, err := h.teamService.CreateTeam(req.Name, req.Type, req.CaptainUserID, req.InviteCode)
	if err != nil {
		handleTeamError(c, err)
		return
	}
	response.Success(c, gin.H{"team": team})
}

// UpdateTeam applies a partial update to a team (§3.5).
//
//	PUT /api/v1/admin/teams/:id  TeamUpdateRequest
func (h *TeamHandler) UpdateTeam(c *gin.Context) {
	teamID, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req TeamUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	changes := map[string]interface{}{}
	if req.Name != "" {
		changes["name"] = req.Name
	}
	if req.Type != "" {
		changes["type"] = req.Type
	}
	if req.InviteCode != "" {
		changes["invite_code"] = req.InviteCode
	}
	if req.Status != "" {
		changes["status"] = req.Status
	}
	if req.CaptainUserID != 0 {
		changes["captain_user_id"] = req.CaptainUserID
	}
	if err := h.teamService.UpdateTeam(teamID, changes); err != nil {
		handleTeamError(c, err)
		return
	}
	team, terr := h.teamService.GetTeam(teamID)
	if terr != nil {
		handleTeamError(c, terr)
		return
	}
	response.Success(c, gin.H{"team": team})
}

// DeactivateTeam soft-disables a team (status -> INACTIVE).
//
//	POST /api/v1/admin/teams/:id/deactivate
func (h *TeamHandler) DeactivateTeam(c *gin.Context) {
	teamID, ok := parseID(c, "id")
	if !ok {
		return
	}
	if err := h.teamService.DeactivateTeam(teamID); err != nil {
		handleTeamError(c, err)
		return
	}
	response.Success(c, gin.H{"ok": true})
}

// AdminTeamMembers returns a team's members (admin console view, includes joined_at).
//
//	GET /api/v1/admin/teams/:id/members
func (h *TeamHandler) AdminTeamMembers(c *gin.Context) {
	teamID, ok := parseID(c, "id")
	if !ok {
		return
	}
	// Admin context has no meaningful "current user"; pass 0 so is_current_user is false.
	list, err := h.teamService.GetTeamMembers(teamID, 0)
	if err != nil {
		handleTeamError(c, err)
		return
	}
	response.Success(c, list)
}
