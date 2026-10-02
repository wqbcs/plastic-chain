package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/response"
)

// GamificationHandler exposes the FE-8 gamification center endpoints.
type GamificationHandler struct {
	gamificationSvc service.GamificationService
}

// NewGamificationHandler builds a GamificationHandler.
func NewGamificationHandler(gamificationSvc service.GamificationService) *GamificationHandler {
	return &GamificationHandler{gamificationSvc: gamificationSvc}
}

// GetCenter returns the caller's gamification center page payload
// (level / streak / today-doubled / badges / milestones).
func (h *GamificationHandler) GetCenter(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		response.Unauthorized(c, "unauthorized")
		return
	}
	center, err := h.gamificationSvc.ListForUser(userID)
	if err != nil {
		response.InternalError(c, "failed to load gamification center")
		return
	}
	response.Success(c, center)
}

// GetAchievements returns the recent achievement activity feed for the caller
// (level-ups / milestones / streaks / daily-bonus events). The in-process
// event bus does not persist, so this surfaces the same computed state the
// center uses — a lightweight, deterministic view for the UI activity card.
func (h *GamificationHandler) GetAchievements(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		response.Unauthorized(c, "unauthorized")
		return
	}
	center, err := h.gamificationSvc.ListForUser(userID)
	if err != nil {
		response.InternalError(c, "failed to load achievements")
		return
	}
	type achievement struct {
		Key   string `json:"key"`
		Label string `json:"label"`
		Done  bool   `json:"done"`
	}
	feed := make([]achievement, 0, len(center.Badges)+len(center.Milestones))
	for _, b := range center.Badges {
		feed = append(feed, achievement{Key: b.Key, Label: b.Name, Done: b.Earned})
	}
	for _, m := range center.Milestones {
		feed = append(feed, achievement{Key: "milestone", Label: m.Label, Done: m.Reached})
	}
	response.Success(c, gin.H{
		"level":        center.Level,
		"streak_days":  center.StreakDays,
		"today_double": center.TodayDoubled,
		"achievements": feed,
	})
}
