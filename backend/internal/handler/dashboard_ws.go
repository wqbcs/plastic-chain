package handler

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/internal/ws"
	"github.com/plastic-chain/backend/pkg/jwt"
)

// dashboardUpgrader upgrades HTTP connections to WebSocket. CheckOrigin is
// permissive for the demo dashboard (anonymous connections are acceptable); in
// production this should validate the Origin header.
var dashboardUpgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

// dashboardProvider adapts the DashboardService to the ws.SnapshotProvider
// interface by marshaling the snapshot into the wire payload.
type dashboardProvider struct {
	svc *service.DashboardService
}

func (p *dashboardProvider) BuildPayload() ([]byte, error) {
	snap, err := p.svc.BuildSnapshot()
	if err != nil {
		return nil, err
	}
	return json.Marshal(snap)
}

// DashboardWSHandler streams realtime dashboard snapshots over WebSocket.
type DashboardWSHandler struct {
	hub *ws.Hub
}

// NewDashboardWSHandler builds the handler and starts the broadcast hub in a
// background goroutine. The hub lives for the process lifetime; call
// handler.hub.Shutdown() on graceful shutdown.
func NewDashboardWSHandler(svc *service.DashboardService) *DashboardWSHandler {
	provider := &dashboardProvider{svc: svc}
	// Empty defaultRoom => the periodic tick broadcasts to ALL connected clients
	// (legacy ops-dashboard behavior). Rooms are only used by the realtime hub.
	hub := ws.NewHub(provider, 3*time.Second, "")
	go hub.Run()
	return &DashboardWSHandler{hub: hub}
}

// Handle upgrades the HTTP connection to WebSocket, optionally authenticates the
// client from a `?token=` query parameter, registers the client with the hub, and
// drives the read/write pumps until the client disconnects.
func (h *DashboardWSHandler) Handle(c *gin.Context) {
	var userID uint64
	authenticated := false
	if token := c.Query("token"); token != "" {
		// Wiring the existing JWT is trivial here: a valid token identifies the
		// user; an invalid/missing token still allows the anonymous demo view.
		if claims, err := jwt.ParseAndValidate(token); err == nil {
			userID = claims.UserID
			authenticated = true
		}
	}

	conn, err := dashboardUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		// The upgrader has already written the failure response to the client.
		return
	}

	client := ws.NewClient(h.hub, conn, userID, authenticated)
	h.hub.Register(client)

	go client.WritePump()
	go client.ReadPump()
}
