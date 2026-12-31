package repository

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupTaskShareDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(&model.TaskShare{}))
	return db
}

// 同一 (user, period) 重复上报 do-nothing，客户端重复上报不能膨胀进度。
func TestTaskShare_Insert_DuplicateNoDoubleCount(t *testing.T) {
	db := setupTaskShareDB(t)
	repo := NewTaskShareRepository(db)

	first, err := repo.Insert(&model.TaskShare{UserID: 1, PeriodKey: "2026-12-29", Channel: "wechat"})
	require.NoError(t, err)
	require.True(t, first)

	second, err := repo.Insert(&model.TaskShare{UserID: 1, PeriodKey: "2026-12-29", Channel: "wechat"})
	require.NoError(t, err)
	require.False(t, second)
}

// CountForUserInWindow 按用户过滤、闭区间计数；区间外与他人记录不计入。
func TestTaskShare_CountForUserInWindow(t *testing.T) {
	db := setupTaskShareDB(t)
	repo := NewTaskShareRepository(db)

	now := time.Now()
	_, err := repo.Insert(&model.TaskShare{UserID: 1, PeriodKey: "p1", Channel: "wechat", SharedAt: now.Add(-2 * time.Hour)})
	require.NoError(t, err)
	_, err = repo.Insert(&model.TaskShare{UserID: 1, PeriodKey: "p2", Channel: "wechat", SharedAt: now.Add(6 * time.Hour)})
	require.NoError(t, err)
	_, err = repo.Insert(&model.TaskShare{UserID: 2, PeriodKey: "p3", Channel: "wechat", SharedAt: now.Add(-1 * time.Hour)})
	require.NoError(t, err)

	n, err := repo.CountForUserInWindow(1, now.Add(-3*time.Hour), now.Add(-30*time.Minute))
	require.NoError(t, err)
	require.Equal(t, int64(1), n)

	// 空区间外计数为 0。
	n, err = repo.CountForUserInWindow(1, now.Add(1*time.Hour), now.Add(3*time.Hour))
	require.NoError(t, err)
	require.Equal(t, int64(0), n)
}
