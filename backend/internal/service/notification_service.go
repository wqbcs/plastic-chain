package service

import (
	"encoding/json"
	"log"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/internal/ws"
)

// NotificationService persists in-app notifications and delivers realtime
// pushes to individual users via the process-internal WebSocket hub (Q2:
// "user:{id}" room, FE-3). Offline users receive the row on next pull
// (GET /notifications); online users also get a WS push.
type NotificationService interface {
	// Notify persists a notification for a single user and pushes it to the
	// user's realtime room (no-op push when the hub is nil, e.g. in tests).
	Notify(userID uint64, eventType, title, body, refType string, refID uint64) error
	// Broadcast persists one notification per audience member (empty audience =
	// every user) and returns the number of rows written.
	Broadcast(audience []uint64, eventType, title, body, refType string, refID uint64) (int64, error)
	// ListForUser returns a user's notifications, newest first, paginated.
	ListForUser(userID uint64, page, pageSize int) ([]model.Notification, int64, error)
	// MarkRead marks a single notification read (ownership-checked by userID).
	MarkRead(id, userID uint64) error
	// MarkAllRead marks every unread notification for userID read; returns count.
	MarkAllRead(userID uint64) (int64, error)
	// UnreadCount returns the number of unread notifications for userID.
	UnreadCount(userID uint64) (int64, error)
	// Stats returns the unread + total counts for the red-dot badge.
	Stats(userID uint64) (NotificationStats, error)
	// GlobalStats returns the platform-wide delivered + read counts (admin).
	GlobalStats() (NotificationGlobalStats, error)
	// Preferences returns the user's explicitly stored switches (eventType ->
	// enabled). Missing entries mean "default on" and are not included.
	Preferences(userID uint64) (map[string]bool, error)
	// SetPreference stores one subscription switch for the user.
	SetPreference(userID uint64, eventType string, enabled bool) error
}

// NotificationStats is the compact payload for the C-end unread badge.
type NotificationStats struct {
	Unread int64 `json:"unread"`
	Total  int64 `json:"total"`
}

// NotificationGlobalStats is the platform-wide delivered/read counts (admin).
type NotificationGlobalStats struct {
	Total int64 `json:"total"`
	Read  int64 `json:"read"`
}

// NotificationEnvelope is the WS wire format pushed to a user's room (§3.3 ②).
type NotificationEnvelope struct {
	Type string             `json:"type"` // "notification"
	Ts   int64              `json:"ts"`   // epoch millis
	Data model.Notification `json:"data"`
}

type notificationService struct {
	repo  *repository.NotificationRepository
	prefs *repository.NotificationPreferenceRepository
	hub   *ws.Hub
}

// NewNotificationService builds a NotificationService backed by the repo and the
// realtime hub. hub may be nil (tests); in that case Notify persists but does not
// push. prefs may be nil (tests / legacy wiring); then every event type is treated
// as subscribed.
func NewNotificationService(repo *repository.NotificationRepository, prefs *repository.NotificationPreferenceRepository, hub *ws.Hub) NotificationService {
	return &notificationService{repo: repo, prefs: prefs, hub: hub}
}

// Notify persists a notification and pushes it to the user's realtime room.
// Events the user has explicitly switched off are dropped before persistence:
// otherwise the C-end toggles would be decorative.
func (s *notificationService) Notify(userID uint64, eventType, title, body, refType string, refID uint64) error {
	if s.prefs != nil {
		enabled, err := s.prefs.IsEnabled(userID, eventType)
		if err != nil {
			// 读偏好失败时不阻断业务通知：丢一条通知比丢整个核销链路更糟。
			log.Printf("[notification] read preference failed user=%d event=%s err=%v", userID, eventType, err)
		} else if !enabled {
			return nil
		}
	}
	n := &model.Notification{
		UserID:    userID,
		EventType: eventType,
		Title:     title,
		Body:      body,
		RefType:   refType,
		RefID:     refID,
	}
	if err := s.repo.Create(n); err != nil {
		return err
	}
	s.push(n)
	return nil
}

// Broadcast persists one notification row per audience member.
func (s *notificationService) Broadcast(audience []uint64, eventType, title, body, refType string, refID uint64) (int64, error) {
	return s.repo.Broadcast(audience, &model.Notification{
		EventType: eventType,
		Title:     title,
		Body:      body,
		RefType:   refType,
		RefID:     refID,
	})
}

// ListForUser returns a user's notifications, newest first, paginated.
func (s *notificationService) ListForUser(userID uint64, page, pageSize int) ([]model.Notification, int64, error) {
	return s.repo.ListForUser(userID, page, pageSize)
}

// MarkRead marks a single notification read.
func (s *notificationService) MarkRead(id, userID uint64) error {
	return s.repo.MarkRead(id, userID)
}

// MarkAllRead marks every unread notification for userID read.
func (s *notificationService) MarkAllRead(userID uint64) (int64, error) {
	return s.repo.MarkAllRead(userID)
}

// UnreadCount returns the number of unread notifications for userID.
func (s *notificationService) UnreadCount(userID uint64) (int64, error) {
	return s.repo.UnreadCount(userID)
}

// Stats returns the unread + total counts for the red-dot badge.
func (s *notificationService) Stats(userID uint64) (NotificationStats, error) {
	unread, err := s.repo.UnreadCount(userID)
	if err != nil {
		return NotificationStats{}, err
	}
	_, total, err := s.repo.ListForUser(userID, 1, 1)
	if err != nil {
		return NotificationStats{}, err
	}
	return NotificationStats{Unread: unread, Total: total}, nil
}

// GlobalStats returns the platform-wide delivered + read counts (admin).
func (s *notificationService) GlobalStats() (NotificationGlobalStats, error) {
	total, err := s.repo.CountAll()
	if err != nil {
		return NotificationGlobalStats{}, err
	}
	read, err := s.repo.CountRead()
	if err != nil {
		return NotificationGlobalStats{}, err
	}
	return NotificationGlobalStats{Total: total, Read: read}, nil
}

// Preferences returns the user's explicit switches; absent keys mean default on.
func (s *notificationService) Preferences(userID uint64) (map[string]bool, error) {
	if s.prefs == nil {
		return map[string]bool{}, nil
	}
	return s.prefs.EnabledMap(userID)
}

// SetPreference stores one subscription switch for the user.
func (s *notificationService) SetPreference(userID uint64, eventType string, enabled bool) error {
	if s.prefs == nil {
		return nil
	}
	return s.prefs.SetEnabled(userID, eventType, enabled)
}

// push marshals the notification envelope and delivers it to the user's room.
func (s *notificationService) push(n *model.Notification) {
	if s.hub == nil {
		return
	}
	env := NotificationEnvelope{
		Type: "notification",
		Ts:   time.Now().UnixMilli(),
		Data: *n,
	}
	payload, err := json.Marshal(env)
	if err != nil {
		return
	}
	s.hub.PublishToUser(n.UserID, payload)
}
