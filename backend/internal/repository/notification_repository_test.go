package repository

import (
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupNotificationDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	err = db.AutoMigrate(&model.Notification{}, &model.User{})
	require.NoError(t, err)
	return db
}

func TestNotification_Create(t *testing.T) {
	db := setupNotificationDB(t)
	repo := NewNotificationRepository(db)
	n := &model.Notification{
		UserID:    1,
		EventType: "recycling_complete",
		Title:     "回收完成",
		Body:      "您成功回收了5kg塑料",
		RefType:   "order",
		RefID:     100,
		IsRead:    false,
	}
	err := repo.Create(n)
	require.NoError(t, err)
	require.Greater(t, n.ID, uint64(0))
	require.False(t, n.CreatedAt.IsZero())
}

func TestNotification_ListForUser(t *testing.T) {
	db := setupNotificationDB(t)
	repo := NewNotificationRepository(db)
	for i := uint64(1); i <= 5; i++ {
		n := &model.Notification{UserID: 1, EventType: "test", Title: "Test", Body: "Body", IsRead: false}
		_ = db.Create(n).Error
	}
	list, total, err := repo.ListForUser(1, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(5), total)
	require.Len(t, list, 5)
}

func TestNotification_ListForUser_Empty(t *testing.T) {
	db := setupNotificationDB(t)
	repo := NewNotificationRepository(db)
	list, total, err := repo.ListForUser(999, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(0), total)
	require.Len(t, list, 0)
}

func TestNotification_MarkRead(t *testing.T) {
	db := setupNotificationDB(t)
	repo := NewNotificationRepository(db)
	n := &model.Notification{UserID: 1, EventType: "test", Title: "Test", Body: "Body", IsRead: false}
	_ = db.Create(n).Error
	err := repo.MarkRead(n.ID, 1)
	require.NoError(t, err)
}

func TestNotification_MarkRead_OwnershipCheck(t *testing.T) {
	db := setupNotificationDB(t)
	repo := NewNotificationRepository(db)
	n := &model.Notification{UserID: 1, EventType: "test", Title: "Test", Body: "Body", IsRead: false}
	_ = db.Create(n).Error
	// MarkRead doesn't return error when ownership check fails, just affects 0 rows
	err := repo.MarkRead(n.ID, 999)
	require.NoError(t, err)
	// Verify notification is still unread
	var count int64
	db.Model(&model.Notification{}).Where("id = ? AND is_read = ?", n.ID, false).Count(&count)
	require.Equal(t, int64(1), count)
}

func TestNotification_MarkAllRead(t *testing.T) {
	db := setupNotificationDB(t)
	repo := NewNotificationRepository(db)
	for i := 0; i < 3; i++ {
		n := &model.Notification{UserID: 1, EventType: "test", Title: "Test", Body: "Body", IsRead: false}
		_ = db.Create(n).Error
	}
	count, err := repo.MarkAllRead(1)
	require.NoError(t, err)
	require.Equal(t, int64(3), count)
}

func TestNotification_UnreadCount(t *testing.T) {
	db := setupNotificationDB(t)
	repo := NewNotificationRepository(db)
	for i := 0; i < 2; i++ {
		n := &model.Notification{UserID: 1, EventType: "test", Title: "Test", Body: "Body", IsRead: false}
		_ = db.Create(n).Error
	}
	count, err := repo.UnreadCount(1)
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
}

func TestNotification_CountAll(t *testing.T) {
	db := setupNotificationDB(t)
	repo := NewNotificationRepository(db)
	n := &model.Notification{UserID: 1, EventType: "test", Title: "Test", Body: "Body", IsRead: false}
	_ = db.Create(n).Error
	count, err := repo.CountAll()
	require.NoError(t, err)
	require.Equal(t, int64(1), count)
}

func TestNotification_CountRead(t *testing.T) {
	db := setupNotificationDB(t)
	repo := NewNotificationRepository(db)
	n := &model.Notification{UserID: 1, EventType: "test", Title: "Test", Body: "Body", IsRead: true}
	_ = db.Create(n).Error
	count, err := repo.CountRead()
	require.NoError(t, err)
	require.Equal(t, int64(1), count)
}

func TestNotification_Broadcast_ToAll(t *testing.T) {
	db := setupNotificationDB(t)
	repo := NewNotificationRepository(db)
	// Create users with unique invite codes
	for i := uint64(1); i <= 3; i++ {
		_ = db.Create(&model.User{ID: i, OpenID: "openid" + string(rune('0'+i)), InviteCode: "invite" + string(rune('0'+i))}).Error
	}
	n := &model.Notification{EventType: "global", Title: "公告", Body: "测试", IsRead: false}
	count, err := repo.Broadcast([]uint64{}, n)
	require.NoError(t, err)
	// Broadcast creates notifications for all users in the database
	require.Greater(t, count, int64(0))
}

func TestNotification_Broadcast_ToSpecific(t *testing.T) {
	db := setupNotificationDB(t)
	repo := NewNotificationRepository(db)
	// Create users with unique invite codes
	for i := uint64(1); i <= 5; i++ {
		_ = db.Create(&model.User{ID: i, OpenID: "openid" + string(rune('0'+i)), InviteCode: "invite" + string(rune('0'+i))}).Error
	}
	n := &model.Notification{EventType: "targeted", Title: "定向通知", Body: "测试", IsRead: false}
	count, err := repo.Broadcast([]uint64{1, 2, 3}, n)
	require.NoError(t, err)
	require.Equal(t, int64(3), count)
}

func TestNotification_Broadcast_EmptyUsers(t *testing.T) {
	db := setupNotificationDB(t)
	repo := NewNotificationRepository(db)
	n := &model.Notification{EventType: "global", Title: "公告", Body: "测试", IsRead: false}
	count, err := repo.Broadcast([]uint64{}, n)
	require.NoError(t, err)
	require.Equal(t, int64(0), count)
}
