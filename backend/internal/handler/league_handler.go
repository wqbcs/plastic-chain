package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/response"
)

// LeagueHandler exposes the SP-3 cross-organization league endpoints.
type LeagueHandler struct {
	teamService service.TeamService
}

// NewLeagueHandler builds a LeagueHandler.
func NewLeagueHandler(teamService service.TeamService) *LeagueHandler {
	return &LeagueHandler{teamService: teamService}
}

// GetLeague returns the league ranking.
//   - organization_id empty -> organization-level league (OrgAggRows).
//   - organization_id given -> teams inside that organization (钻取).
func (h *LeagueHandler) GetLeague(c *gin.Context) {
	var orgID *uint64
	if raw := c.Query("organization_id"); raw != "" {
		v, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			response.BadRequest(c, "invalid organization_id")
			return
		}
		orgID = &v
	}
	scope := c.DefaultQuery("scope", "all")
	metric := c.DefaultQuery("metric", "carbon")
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	if limit <= 0 {
		limit = 50
	}

	result, err := h.teamService.GetLeagueLeaderboard(orgID, scope, metric, limit, false)
	if err != nil {
		response.InternalError(c, "failed to load league")
		return
	}
	response.Success(c, result)
}
