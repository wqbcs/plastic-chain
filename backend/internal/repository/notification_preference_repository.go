package repository

import (
	"errors"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// NotificationPreferenceRepository persists per-user notification subscription
// switches. Absence of a row means "default on"; only explicit choices are stored.
type NotificationPreferenceRepository struct {
	*BaseRepository
}

func NewNotificationPreferenceRepository(db *gorm.DB) *NotificationPreferenceRepository {
	return &NotificationPreferenceRepository{NewBaseRepository(db)}
}

// SetEnabled upserts one (user, event) switch. The unique index guarantees a
// single row per pair even under concurrent taps.
func (r *NotificationPreferenceRepository) SetEnabled(userID uint64, eventType string, enabled bool) error {
	if userID == 0 || eventType == "" {
		return errors.New("notification preference: userID and eventType are required")
	}
	now := time.Now()
	pref := &model.NotificationPreference{
		UserID:    userID,
		EventType: eventType,
		Enabled:   enabled,
		CreatedAt: now,
		UpdatedAt: now,
	}
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}, {Name: "event_type"}},
		DoUpdates: clause.AssignmentColumns([]string{"enabled", "updated_at"}),
	}).Create(pref).Error
}

// IsEnabled reports whether the user has that event type switched on.
// Missing row = default on, so a freshly registered user receives everything.
func (r *NotificationPreferenceRepository) IsEnabled(userID uint64, eventType string) (bool, error) {
	var pref model.NotificationPreference
	err := r.db.Where("user_id = ? AND event_type = ?", userID, eventType).First(&pref).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return true, nil
	}
	if err != nil {
		return true, err
	}
	return pref.Enabled, nil
}

// EnabledMap returns only the explicitly stored switches, keyed by event type.
// The C-end merges this over its defaults; we never fabricate the catalog here.
func (r *NotificationPreferenceRepository) EnabledMap(userID uint64) (map[string]bool, error) {
	var rows []model.NotificationPreference
	if err := r.db.Where("user_id = ?", userID).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(rows))
	for _, row := range rows {
		out[row.EventType] = row.Enabled
	}
	return out, nil
}
