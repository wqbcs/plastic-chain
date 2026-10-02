package repository

import (
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"gorm.io/gorm"
)

// NotificationRepository persists in-app notifications (FE-3).
type NotificationRepository struct {
	*BaseRepository
}

func NewNotificationRepository(db *gorm.DB) *NotificationRepository {
	return &NotificationRepository{NewBaseRepository(db)}
}

// Create persists a single notification row.
func (r *NotificationRepository) Create(n *model.Notification) error {
	if n.CreatedAt.IsZero() {
		n.CreatedAt = time.Now()
	}
	return r.db.Create(n).Error
}

// ListForUser returns a user's notifications, newest first, paginated.
func (r *NotificationRepository) ListForUser(userID uint64, page, pageSize int) ([]model.Notification, int64, error) {
	var list []model.Notification
	var total int64
	if err := r.db.Model(&model.Notification{}).Where("user_id = ?", userID).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * pageSize
	err := r.db.Where("user_id = ?", userID).Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&list).Error
	return list, total, err
}

// MarkRead marks a single notification read, but only if it belongs to userID.
func (r *NotificationRepository) MarkRead(id, userID uint64) error {
	now := time.Now()
	return r.db.Model(&model.Notification{}).
		Where("id = ? AND user_id = ?", id, userID).
		Updates(map[string]interface{}{"is_read": true, "read_at": &now, "updated_at": now}).Error
}

// MarkAllRead marks every unread notification for userID as read and returns the
// count of rows affected.
func (r *NotificationRepository) MarkAllRead(userID uint64) (int64, error) {
	now := time.Now()
	res := r.db.Model(&model.Notification{}).
		Where("user_id = ? AND is_read = ?", userID, false).
		Updates(map[string]interface{}{"is_read": true, "read_at": &now, "updated_at": now})
	return res.RowsAffected, res.Error
}

// UnreadCount returns the number of unread notifications for userID.
func (r *NotificationRepository) UnreadCount(userID uint64) (int64, error) {
	var count int64
	err := r.db.Model(&model.Notification{}).Where("user_id = ? AND is_read = ?", userID, false).Count(&count).Error
	return count, err
}

// CountAll returns the total number of notification rows (admin stats).
func (r *NotificationRepository) CountAll() (int64, error) {
	var count int64
	err := r.db.Model(&model.Notification{}).Count(&count).Error
	return count, err
}

// CountRead returns the number of read notification rows (admin stats).
func (r *NotificationRepository) CountRead() (int64, error) {
	var count int64
	err := r.db.Model(&model.Notification{}).Where("is_read = ?", true).Count(&count).Error
	return count, err
}

// Broadcast inserts one notification row per audience member. An empty audience
// broadcasts to every user (used for contest_start / global announcements).
func (r *NotificationRepository) Broadcast(audience []uint64, n *model.Notification) (int64, error) {
	users := audience
	if len(users) == 0 {
		var all []model.User
		if err := r.db.Model(&model.User{}).Select("id").Find(&all).Error; err != nil {
			return 0, err
		}
		users = make([]uint64, 0, len(all))
		for _, u := range all {
			users = append(users, u.ID)
		}
	}
	if len(users) == 0 {
		return 0, nil
	}
	now := time.Now()
	rows := make([]model.Notification, 0, len(users))
	for _, uid := range users {
		rows = append(rows, model.Notification{
			UserID:    uid,
			EventType: n.EventType,
			Title:     n.Title,
			Body:      n.Body,
			RefType:   n.RefType,
			RefID:     n.RefID,
			IsRead:    false,
			CreatedAt: now,
		})
	}
	if err := r.db.Create(&rows).Error; err != nil {
		return 0, err
	}
	return int64(len(rows)), nil
}
