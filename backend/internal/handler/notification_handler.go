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
// yet); this endpoint documents the types the system actually emits, plus the
// default. 目录由 service 层统一维护，避免 handler 与真实发通知的调用点漂移。
//
//	GET /api/v1/notifications/settings
func (h *NotificationHandler) Settings(c *gin.Context) {
	response.Success(c, gin.H{
		"types":      service.NotificationEventCatalog(),
		"default_on": true,
	})
}

// Preferences returns the caller's explicitly stored subscription switches.
// Missing keys mean "default on"; the C-end merges them over the catalog.
//
//	GET /api/v1/notifications/preferences
func (h *NotificationHandler) Preferences(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		response.Unauthorized(c, "unauthorized")
		return
	}
	prefs, err := h.svc.Preferences(userID)
	if err != nil {
		response.InternalError(c, "failed to load notification preferences")
		return
	}
	response.Success(c, gin.H{"preferences": prefs})
}

// SetPreference stores one subscription switch for the caller. Only event types
// in the real catalog are accepted, so a typo cannot silently create a row that
// matches nothing.
//
//	PUT /api/v1/notifications/preferences
func (h *NotificationHandler) SetPreference(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		response.Unauthorized(c, "unauthorized")
		return
	}
	var req struct {
		EventType string `json:"event_type" binding:"required"`
		Enabled   *bool  `json:"enabled" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Enabled == nil {
		response.BadRequest(c, "event_type and enabled are required")
		return
	}
	if !service.IsKnownNotificationEventType(req.EventType) {
		response.BadRequest(c, "unknown event_type")
		return
	}
	if err := h.svc.SetPreference(userID, req.EventType, *req.Enabled); err != nil {
		response.InternalError(c, "failed to save notification preference")
		return
	}
	response.Success(c, gin.H{"ok": true})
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
