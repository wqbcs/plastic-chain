package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	"github.com/plastic-chain/backend/internal/ws"
	"github.com/plastic-chain/backend/pkg/jwt"
)

// notifyUpgrader upgrades HTTP connections to WebSocket (permissive origin).
var notifyUpgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

// NotifyWSHandler streams realtime notifications to a single C-end user over
// the "user:{id}" room (FE-3). A valid ?token= JWT subscribes the connection to
// that user's room so pushes from NotificationService are delivered.
type NotifyWSHandler struct {
	hub *ws.Hub
}

// NewNotifyWSHandler builds the handler with the realtime hub.
func NewNotifyWSHandler(hub *ws.Hub) *NotifyWSHandler {
	return &NotifyWSHandler{hub: hub}
}

// Handle upgrades the connection, authenticates the optional token, subscribes
// the client to its "user:{id}" room, and drives the read/write pumps.
//
//	GET /ws/notify?token=<userJWT>
func (h *NotifyWSHandler) Handle(c *gin.Context) {
	var userID uint64
	if token := c.Query("token"); token != "" {
		if claims, err := jwt.ParseAndValidate(token); err == nil {
			userID = claims.UserID
		}
	}

	conn, err := notifyUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	client := ws.NewClient(h.hub, conn, userID, userID != 0)
	h.hub.Register(client)
	if userID != 0 {
		h.hub.Subscribe(client, "user:"+strconv.FormatUint(userID, 10))
	}

	go client.WritePump()
	go client.ReadPump()
}
