package handler

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/response"
)

// SocialHandler exposes the gamification endpoints: leaderboards, challenges
// and achievement badges.
type SocialHandler struct {
	leaderboardService service.LeaderboardService
	challengeService   service.ChallengeService
	badgeService       service.BadgeService
}

// NewSocialHandler builds a SocialHandler from the gamification services.
func NewSocialHandler(leaderboardService service.LeaderboardService, challengeService service.ChallengeService, badgeService service.BadgeService) *SocialHandler {
	return &SocialHandler{
		leaderboardService: leaderboardService,
		challengeService:   challengeService,
		badgeService:       badgeService,
	}
}

// Leaderboard returns the top users for a metric (?metric=points|carbon).
//
// 登录用户额外拿到 me{rank,score,in_top}：榜单只列前 N，真实用户几乎永远
// 排在演示数据后面、看不到自己那一行。没有 me，页面上就只剩「别人的排名」，
// 而「排行榜前十」这类徽章也失去了在榜页自证的可能。
func (h *SocialHandler) Leaderboard(c *gin.Context) {
	metric := c.DefaultQuery("metric", service.MetricPoints)
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	if limit <= 0 {
		limit = 50
	}

	entries, err := h.leaderboardService.GetTop(metric, limit)
	if err != nil {
		response.InternalError(c, "failed to build leaderboard")
		return
	}

	payload := gin.H{"metric": metric, "entries": entries}
	if userID, ok := requireUserID(c); ok {
		if rank, score, rankErr := h.leaderboardService.GetRank(userID, metric); rankErr == nil && rank > 0 {
			inTop := false
			for _, e := range entries {
				if e.UserID == userID {
					inTop = true
					break
				}
			}
			payload["me"] = gin.H{"rank": rank, "score": score, "in_top": inTop}
		}
	}
	response.Success(c, payload)
}

// Challenges lists currently-active challenges.
func (h *SocialHandler) Challenges(c *gin.Context) {
	challenges, err := h.challengeService.ListActive()
	if err != nil {
		response.InternalError(c, "failed to list challenges")
		return
	}
	response.Success(c, gin.H{"challenges": challenges})
}

// ChallengeProgress returns the authenticated user's progress on one challenge.
func (h *SocialHandler) ChallengeProgress(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		response.Unauthorized(c, "unauthorized")
		return
	}

	idStr := strings.TrimPrefix(c.Param("id"), "/challenges/")
	challengeID, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil {
		response.BadRequest(c, "invalid challenge id")
		return
	}

	progress, err := h.challengeService.GetProgress(userID, challengeID)
	if err != nil {
		response.InternalError(c, "failed to compute challenge progress")
		return
	}
	response.Success(c, gin.H{"progress": progress})
}

// Badges returns the user's earned / unearned achievement badges.
func (h *SocialHandler) Badges(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		response.Unauthorized(c, "unauthorized")
		return
	}

	badges, err := h.badgeService.Compute(userID)
	if err != nil {
		response.InternalError(c, "failed to compute badges")
		return
	}
	response.Success(c, gin.H{"badges": badges})
}
