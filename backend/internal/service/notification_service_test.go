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
		&model.NotificationPreference{},
	))
	return db
}

func newNotificationService(t *testing.T, db *gorm.DB) NotificationService {
	t.Helper()
	repo := repository.NewNotificationRepository(db)
	return NewNotificationService(repo, repository.NewNotificationPreferenceRepository(db), nil)
}

// TestNotificationList_RepoErrorPropagates pins the list failure contract: with a
// closed SQL handle the query must return the repo error, a nil slice and zero total.
func TestNotificationList_RepoErrorPropagates(t *testing.T) {
	db := setupNotificationDB(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	svc := newNotificationService(t, db)

	rows, total, err := svc.ListForUser(1, 1, 10)
	require.Error(t, err, "expected repo query error to propagate")
	require.Nil(t, rows)
	require.Zero(t, total)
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

// 关闭某类订阅后，服务端必须真的不再落库——否则 C 端开关只是装饰。
func TestNotificationService_Notify_SkipsDisabledEvent(t *testing.T) {
	db := setupNotificationDB(t)
	svc := newNotificationService(t, db)

	require.NoError(t, svc.SetPreference(1, "planet_unlock", false))
	require.NoError(t, svc.Notify(1, "planet_unlock", "星球解锁", "水星", "planet", 0))

	list, total, err := svc.ListForUser(1, 1, 10)
	require.NoError(t, err)
	assert.Equal(t, int64(0), total)
	assert.Empty(t, list)

	// 其它事件类型不受影响（默认开启）。
	require.NoError(t, svc.Notify(1, "verify_pass", "核验通过", "订单已核验", "order", 1))
	_, total, err = svc.ListForUser(1, 1, 10)
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
}

// 没有偏好记录时默认开启；再次打开后恢复投递。
func TestNotificationService_Preferences_UpsertAndDefaultOn(t *testing.T) {
	db := setupNotificationDB(t)
	svc := newNotificationService(t, db)

	// 新用户：显式偏好为空，但 Notify 仍然投递。
	prefs, err := svc.Preferences(2)
	require.NoError(t, err)
	assert.Empty(t, prefs)

	require.NoError(t, svc.Notify(2, "streak_unlock", "徽章解锁", "连续 3 天", "badge", 0))
	_, total, err := svc.ListForUser(2, 1, 10)
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)

	require.NoError(t, svc.SetPreference(2, "streak_unlock", false))
	prefs, err = svc.Preferences(2)
	require.NoError(t, err)
	assert.False(t, prefs["streak_unlock"])

	// 再次打开：同一唯一键应就地更新，而不是插入第二行。
	require.NoError(t, svc.SetPreference(2, "streak_unlock", true))
	prefs, err = svc.Preferences(2)
	require.NoError(t, err)
	assert.True(t, prefs["streak_unlock"])

	var count int64
	require.NoError(t, db.Model(&model.NotificationPreference{}).
		Where("user_id = ? AND event_type = ?", 2, "streak_unlock").Count(&count).Error)
	assert.Equal(t, int64(1), count)
}
