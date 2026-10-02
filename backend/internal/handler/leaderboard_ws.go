package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/internal/ws"
)

// leaderboardUpgrader upgrades HTTP connections to WebSocket (permissive
// origin for the demo big screen; production should validate Origin).
var leaderboardUpgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

// LeaderboardWSHandler streams the realtime team/personal leaderboard to the
// SP-1 big screen over the "board:live" room (Q2). The scope/metric can be
// selected via query (?scope=&metric=) which updates the shared provider.
type LeaderboardWSHandler struct {
	hub      *ws.Hub
	provider *service.LeaderboardProvider
}

// NewLeaderboardWSHandler builds the handler with the realtime hub and the
// shared leaderboard provider (so connect-time scope/metric selection drives
// the hub's periodic tick).
func NewLeaderboardWSHandler(hub *ws.Hub, provider *service.LeaderboardProvider) *LeaderboardWSHandler {
	return &LeaderboardWSHandler{hub: hub, provider: provider}
}

// Handle upgrades the connection, joins the "board:live" room, and drives the
// read/write pumps until disconnect.
//
//	GET /ws/leaderboard?scope=all|week|month|season&metric=carbon|points&token=<optional>
func (h *LeaderboardWSHandler) Handle(c *gin.Context) {
	scope := c.Query("scope")
	metric := c.Query("metric")
	if scope != "" || metric != "" {
		h.provider.SetScopeMetric(scope, metric)
	}

	conn, err := leaderboardUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	client := ws.NewClient(h.hub, conn, 0, false)
	h.hub.Register(client)
	h.hub.Subscribe(client, "board:live")

	go client.WritePump()
	go client.ReadPump()
}
