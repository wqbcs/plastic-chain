package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/response"
)

// BigScreenHandler serves the SP-1 realtime big-screen snapshot over HTTP so
// the front-end can fetch a stable first frame immediately (without waiting
// up to HubTick for the first WS push) and recover after a WS reconnect.
// The periodic live updates are still delivered via the "/ws/leaderboard"
// stream (board:live room) — this endpoint is the idempotent seed.
type BigScreenHandler struct {
	svc *service.BigScreenService
}

// NewBigScreenHandler builds a BigScreenHandler.
func NewBigScreenHandler(svc *service.BigScreenService) *BigScreenHandler {
	return &BigScreenHandler{svc: svc}
}

// Snapshot returns the current leaderboard snapshot for the big screen.
//
//	GET /api/v1/admin/bigscreen/snapshot?scope=all|week|month|season&metric=carbon|points&limit=10
func (h *BigScreenHandler) Snapshot(c *gin.Context) {
	scope := c.DefaultQuery("scope", "all")
	metric := c.DefaultQuery("metric", "carbon")
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	if limit <= 0 || limit > 100 {
		limit = 10
	}
	snap, err := h.svc.BuildSnapshot(scope, metric, limit)
	if err != nil {
		response.InternalError(c, "failed to build snapshot")
		return
	}
	response.Success(c, snap)
}
