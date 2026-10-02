package service

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupNotificationDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(
		&model.User{},
		&model.Notification{},
	))
	return db
}

func newNotificationService(t *testing.T, db *gorm.DB) NotificationService {
	t.Helper()
	repo := repository.NewNotificationRepository(db)
	return NewNotificationService(repo, nil)
}

func TestNotificationService_Notify(t *testing.T) {
	db := setupNotificationDB(t)
	svc := newNotificationService(t, db)

	err := svc.Notify(1, "info", "Title", "Body", "order", 100)
	require.NoError(t, err)

	n, total, err := svc.ListForUser(1, 1, 10)
	require.NoError(t, err)
	require.Len(t, n, 1)
	assert.Equal(t, "Title", n[0].Title)
	assert.Equal(t, int64(1), total)
}

func TestNotificationService_Broadcast(t *testing.T) {
	db := setupNotificationDB(t)
	svc := newNotificationService(t, db)

	_ = db.Create(&model.User{OpenID: "u1", Nickname: "User1", InviteCode: "code-u1"})
	_ = db.Create(&model.User{OpenID: "u2", Nickname: "User2", InviteCode: "code-u2"})

	count, err := svc.Broadcast([]uint64{1, 2}, "info", "Broadcast", "Body", "test", 0)
	require.NoError(t, err)
	assert.Equal(t, int64(2), count)
}

func TestNotificationService_ListForUser(t *testing.T) {
	db := setupNotificationDB(t)
	svc := newNotificationService(t, db)

	_ = svc.Notify(1, "a", "T1", "B1", "x", 1)
	_ = svc.Notify(1, "b", "T2", "B2", "x", 2)
	_ = svc.Notify(2, "c", "T3", "B3", "x", 3)

	t.Run("list notifications for user 1", func(t *testing.T) {
		n, total, err := svc.ListForUser(1, 1, 10)
		require.NoError(t, err)
		require.Len(t, n, 2)
		assert.Equal(t, int64(2), total)
	})

	t.Run("list notifications for user 2", func(t *testing.T) {
		n, total, err := svc.ListForUser(2, 1, 10)
		require.NoError(t, err)
		require.Len(t, n, 1)
		assert.Equal(t, int64(1), total)
	})
}

func TestNotificationService_MarkRead(t *testing.T) {
	db := setupNotificationDB(t)
	svc := newNotificationService(t, db)

	_ = svc.Notify(1, "a", "T1", "B1", "x", 1)
	n, _, _ := svc.ListForUser(1, 1, 10)
	require.Len(t, n, 1)

	t.Run("mark read", func(t *testing.T) {
		err := svc.MarkRead(n[0].ID, 1)
		require.NoError(t, err)
	})

	t.Run("mark read wrong user", func(t *testing.T) {
		// MarkRead silently succeeds even if user doesn't own the notification
		err := svc.MarkRead(n[0].ID, 999)
		require.NoError(t, err)
	})
}

func TestNotificationService_MarkAllRead(t *testing.T) {
	db := setupNotificationDB(t)
	svc := newNotificationService(t, db)

	_ = svc.Notify(1, "a", "T1", "B1", "x", 1)
	_ = svc.Notify(1, "b", "T2", "B2", "x", 2)

	count, err := svc.MarkAllRead(1)
	require.NoError(t, err)
	assert.Equal(t, int64(2), count)

	stats, err := svc.Stats(1)
	require.NoError(t, err)
	assert.Equal(t, int64(0), stats.Unread)
}

func TestNotificationService_UnreadCount(t *testing.T) {
	db := setupNotificationDB(t)
	svc := newNotificationService(t, db)

	_ = svc.Notify(1, "a", "T1", "B1", "x", 1)
	_ = svc.Notify(1, "b", "T2", "B2", "x", 2)
	_ = svc.Notify(1, "c", "T3", "B3", "x", 3)
	_ = svc.MarkRead(1, 1)

	count, err := svc.UnreadCount(1)
	require.NoError(t, err)
	assert.Equal(t, int64(2), count)
}

func TestNotificationService_Stats(t *testing.T) {
	db := setupNotificationDB(t)
	svc := newNotificationService(t, db)

	_ = svc.Notify(1, "a", "T1", "B1", "x", 1)
	_ = svc.Notify(1, "b", "T2", "B2", "x", 2)
	_ = svc.MarkRead(1, 1)

	stats, err := svc.Stats(1)
	require.NoError(t, err)
	assert.Equal(t, int64(1), stats.Unread)
	assert.Equal(t, int64(2), stats.Total)
}

func TestNotificationService_GlobalStats(t *testing.T) {
	db := setupNotificationDB(t)
	svc := newNotificationService(t, db)

	_ = svc.Notify(1, "a", "T1", "B1", "x", 1)
	_ = svc.Notify(2, "b", "T2", "B2", "x", 2)
	_ = svc.Notify(1, "c", "T3", "B3", "x", 3)
	_ = svc.MarkRead(1, 1)

	stats, err := svc.GlobalStats()
	require.NoError(t, err)
	assert.Equal(t, int64(3), stats.Total)
	assert.Equal(t, int64(1), stats.Read)
}
