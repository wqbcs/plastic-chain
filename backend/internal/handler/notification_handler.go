package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/pkg/response"
)

// NotificationHandler serves the FE-3 notification center (C-end) and the admin
// broadcast / stats endpoints.
type NotificationHandler struct {
	svc service.NotificationService
}

// NewNotificationHandler builds a NotificationHandler.
func NewNotificationHandler(svc service.NotificationService) *NotificationHandler {
	return &NotificationHandler{svc: svc}
}

// List returns the caller's notifications, newest first, paginated (C-end).
//
//	GET /api/v1/notifications?page=1&page_size=20
func (h *NotificationHandler) List(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		response.Unauthorized(c, "unauthorized")
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	list, total, err := h.svc.ListForUser(userID, page, pageSize)
	if err != nil {
		response.InternalError(c, "failed to list notifications")
		return
	}
	response.Paginated(c, list, total, page, pageSize)
}

// Stats returns the unread + total counts for the red-dot badge (C-end).
//
//	GET /api/v1/notifications/stats
func (h *NotificationHandler) Stats(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		response.Unauthorized(c, "unauthorized")
		return
	}
	stats, err := h.svc.Stats(userID)
	if err != nil {
		response.InternalError(c, "failed to load stats")
		return
	}
	response.Success(c, stats)
}

// Settings returns the notification event-type catalog the C-end can toggle.
// Subscription persistence is client-side for R12 (no per-user preference row
// yet); this endpoint documents the available types and the default.
//
//	GET /api/v1/notifications/settings
func (h *NotificationHandler) Settings(c *gin.Context) {
	response.Success(c, gin.H{
		"types": []gin.H{
			{"event_type": "deposit_success", "label": "投递成功"},
			{"event_type": "points_credited", "label": "积分到账"},
			{"event_type": "rank_changed", "label": "排名变化"},
			{"event_type": "contest_start", "label": "赛事开始"},
			{"event_type": "verify_pass", "label": "核验通过"},
			{"event_type": "issue_reported", "label": "异常上报"},
		},
		"default_on": true,
	})
}

// Read marks a single notification read (ownership-checked by the service).
//
//	POST /api/v1/notifications/:id/read
func (h *NotificationHandler) Read(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		response.Unauthorized(c, "unauthorized")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	if err := h.svc.MarkRead(id, userID); err != nil {
		response.InternalError(c, "failed to mark read")
		return
	}
	response.Success(c, gin.H{"ok": true})
}

// ReadAll marks every unread notification for the caller read.
//
//	POST /api/v1/notifications/read-all
func (h *NotificationHandler) ReadAll(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		response.Unauthorized(c, "unauthorized")
		return
	}
	count, err := h.svc.MarkAllRead(userID)
	if err != nil {
		response.InternalError(c, "failed to mark all read")
		return
	}
	response.Success(c, gin.H{"count": count})
}

// Broadcast sends a notification to an audience (admin). An empty audience
// broadcasts to every user (e.g. contest_start).
//
//	POST /api/v1/admin/notifications/broadcast
func (h *NotificationHandler) Broadcast(c *gin.Context) {
	var req struct {
		Audience  []uint64 `json:"audience"`
		EventType string   `json:"event_type" binding:"required"`
		Title     string   `json:"title" binding:"required"`
		Body      string   `json:"body"`
		RefType   string   `json:"ref_type"`
		RefID     uint64   `json:"ref_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	count, err := h.svc.Broadcast(req.Audience, req.EventType, req.Title, req.Body, req.RefType, req.RefID)
	if err != nil {
		response.InternalError(c, "broadcast failed")
		return
	}
	response.Success(c, gin.H{"count": count})
}

// AdminStats returns the platform-wide delivered + read counts (admin).
//
//	GET /api/v1/admin/notifications/stats
func (h *NotificationHandler) AdminStats(c *gin.Context) {
	stats, err := h.svc.GlobalStats()
	if err != nil {
		response.InternalError(c, "failed to load stats")
		return
	}
	response.Success(c, stats)
}
