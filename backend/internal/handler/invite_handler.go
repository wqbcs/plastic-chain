package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/response"
)

// InviteHandler exposes invite/referral endpoints.
type InviteHandler struct {
	inviteService service.InviteService
}

// NewInviteHandler builds an InviteHandler.
func NewInviteHandler(inviteService service.InviteService) *InviteHandler {
	return &InviteHandler{inviteService: inviteService}
}

// requireUserID extracts the authenticated user id set by AuthRequired.
func requireUserID(c *gin.Context) (uint64, bool) {
	v, ok := c.Get("user_id")
	if !ok {
		return 0, false
	}
	id, ok := v.(uint64)
	return id, ok
}

// BindInvite binds the current user to an inviter using a supplied invite code.
func (h *InviteHandler) BindInvite(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		response.Unauthorized(c, "unauthorized")
		return
	}

	var req struct {
		InviteCode string `json:"invite_code"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "missing invite_code")
		return
	}

	if err := h.inviteService.BindInvite(userID, req.InviteCode); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, gin.H{"message": "invite bound"})
}

// GetStats returns the current user's invite statistics.
func (h *InviteHandler) GetStats(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		response.Unauthorized(c, "unauthorized")
		return
	}

	stats, err := h.inviteService.GetInviteStats(userID)
	if err != nil {
		response.InternalError(c, "failed to get invite stats")
		return
	}
	invitees, lerr := h.inviteService.ListInvitees(userID, 20)
	if lerr != nil {
		// 明细与统计来自同一服务：查不出明细就不应该编造一个空列表。
		response.InternalError(c, "failed to get invite stats")
		return
	}
	response.Success(c, gin.H{
		"invited_total":  stats.InvitedTotal,
		"rewarded_count": stats.RewardedCount,
		"earned_points":  stats.EarnedPoints,
		"invited_users":  invitees,
	})
}
