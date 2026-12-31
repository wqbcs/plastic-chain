package repository

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupNotificationPreferenceDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(&model.NotificationPreference{}))
	return db
}

// 缺记录 = 默认开启：新用户没显式关掉的事件类型必须视为 on。
func TestNotificationPreference_IsEnabled_DefaultOn(t *testing.T) {
	db := setupNotificationPreferenceDB(t)
	repo := NewNotificationPreferenceRepository(db)

	on, err := repo.IsEnabled(42, "challenge_start")
	require.NoError(t, err)
	require.True(t, on)
}

// 显式关闭必须落库并被读到 false，不能被默认值 true 盖回去。
func TestNotificationPreference_SetEnabled_ToggleOff(t *testing.T) {
	db := setupNotificationPreferenceDB(t)
	repo := NewNotificationPreferenceRepository(db)

	require.NoError(t, repo.SetEnabled(42, "challenge_start", false))

	on, err := repo.IsEnabled(42, "challenge_start")
	require.NoError(t, err)
	require.False(t, on)

	// 同一 (user, event) 二次写入是 upsert，不得产生重复行。
	require.NoError(t, repo.SetEnabled(42, "challenge_start", true))
	on, err = repo.IsEnabled(42, "challenge_start")
	require.NoError(t, err)
	require.True(t, on)

	var count int64
	db.Model(&model.NotificationPreference{}).Where("user_id = ? AND event_type = ?", 42, "challenge_start").Count(&count)
	require.Equal(t, int64(1), count)
}

// EnabledMap 只回显显式存储的开关，键为事件类型，不编造目录。
func TestNotificationPreference_EnabledMap(t *testing.T) {
	db := setupNotificationPreferenceDB(t)
	repo := NewNotificationPreferenceRepository(db)

	require.NoError(t, repo.SetEnabled(7, "a", true))
	require.NoError(t, repo.SetEnabled(7, "b", false))
	require.NoError(t, repo.SetEnabled(8, "c", true))

	m, err := repo.EnabledMap(7)
	require.NoError(t, err)
	require.Equal(t, map[string]bool{"a": true, "b": false}, m)
}

// 空入参必须被拒：0 用户 / 空事件类型不允许落一行无意义记录。
func TestNotificationPreference_SetEnabled_Validation(t *testing.T) {
	db := setupNotificationPreferenceDB(t)
	repo := NewNotificationPreferenceRepository(db)

	require.Error(t, repo.SetEnabled(0, "a", true))
	require.Error(t, repo.SetEnabled(7, "", true))
}
