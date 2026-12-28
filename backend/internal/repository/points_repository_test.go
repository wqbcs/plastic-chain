package repository

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupPointsDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.PointsTransaction{}, &model.User{}))
	return db
}

// seedLeaderboardUsers 建出榜单查询需要的用户行。
// 排行榜查询已 JOIN users 过滤 TEST 账号（00011），没有用户行就 JOIN 不到 ——
// 这是测试数据缺失，不是实现放宽。
func seedLeaderboardUsers(t *testing.T, db *gorm.DB, ids ...uint64) {
	t.Helper()
	for _, id := range ids {
		// invite_code 是唯一索引：空串会互相冲突，必须每行不同。
		require.NoError(t, db.Create(&model.User{
			ID:         id,
			OpenID:     "test-user-" + string(rune('a'+id)),
			InviteCode: "INV" + string(rune('a'+id)),
			Nickname:   "测试用户",
			DataSource: model.DataSourceReal,
		}).Error)
	}
}

func TestPointsTransaction_Create(t *testing.T) {
	db := setupPointsDB(t)
	repo := NewPointsTransactionRepository(db)

	tx := &model.PointsTransaction{
		UserID: 1,
		Amount: 100,
		Type:   "EARN",
	}
	err := repo.Create(tx)
	require.NoError(t, err)
	require.Greater(t, tx.ID, uint64(0))
	require.False(t, tx.CreatedAt.IsZero())
}

func TestPointsTransaction_UserPoints(t *testing.T) {
	db := setupPointsDB(t)
	repo := NewPointsTransactionRepository(db)

	db.Create(&model.PointsTransaction{UserID: 1, Amount: 100, Type: "EARN"})
	db.Create(&model.PointsTransaction{UserID: 1, Amount: 50, Type: "EARN"})
	db.Create(&model.PointsTransaction{UserID: 1, Amount: -30, Type: "SPEND"})

	total, err := repo.UserPoints(1)
	require.NoError(t, err)
	require.Equal(t, 120, total)
}

func TestPointsTransaction_SumForUserInWindow(t *testing.T) {
	db := setupPointsDB(t)
	repo := NewPointsTransactionRepository(db)

	now := time.Now()
	db.Create(&model.PointsTransaction{UserID: 1, Amount: 100, Type: "EARN", CreatedAt: now.Add(-2 * time.Hour)})
	db.Create(&model.PointsTransaction{UserID: 1, Amount: 50, Type: "EARN", CreatedAt: now.Add(-1 * time.Hour)})
	db.Create(&model.PointsTransaction{UserID: 1, Amount: 200, Type: "EARN", CreatedAt: now.Add(1 * time.Hour)})

	sum, err := repo.SumForUserInWindow(1, now.Add(-24*time.Hour), now.Add(30*time.Minute))
	require.NoError(t, err)
	require.Equal(t, 150, sum)
}

func TestPointsTransaction_TopUsersByPoints(t *testing.T) {
	db := setupPointsDB(t)
	repo := NewPointsTransactionRepository(db)

	seedLeaderboardUsers(t, db, 1, 2, 3)
	db.Create(&model.PointsTransaction{UserID: 1, Amount: 100, Type: "EARN"})
	db.Create(&model.PointsTransaction{UserID: 2, Amount: 200, Type: "EARN"})
	db.Create(&model.PointsTransaction{UserID: 3, Amount: 50, Type: "EARN"})

	top, err := repo.TopUsersByPoints(2)
	require.NoError(t, err)
	require.Len(t, top, 2)
	require.Equal(t, uint64(2), top[0].UserID)
	require.Equal(t, float64(200), top[0].Score)
}

func TestPointsTransaction_ListByUser(t *testing.T) {
	db := setupPointsDB(t)
	repo := NewPointsTransactionRepository(db)

	for i := 0; i < 5; i++ {
		db.Create(&model.PointsTransaction{UserID: 1, Amount: 100, Type: "EARN", SourceType: "RECYCLE"})
	}
	for i := 0; i < 3; i++ {
		db.Create(&model.PointsTransaction{UserID: 1, Amount: 50, Type: "SPEND", SourceType: "EXCHANGE"})
	}

	rows, total, err := repo.ListByUser(1, 1, 3, "")
	require.NoError(t, err)
	require.Equal(t, int64(8), total)
	require.Len(t, rows, 3)
}

func TestPointsTransaction_ListByUser_FilterSourceType(t *testing.T) {
	db := setupPointsDB(t)
	repo := NewPointsTransactionRepository(db)

	db.Create(&model.PointsTransaction{UserID: 1, Amount: 100, Type: "EARN", SourceType: "RECYCLE"})
	db.Create(&model.PointsTransaction{UserID: 1, Amount: 50, Type: "SPEND", SourceType: "EXCHANGE"})

	rows, total, err := repo.ListByUser(1, 1, 10, "RECYCLE")
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, rows, 1)
}

func TestPointsTransaction_SumAbsAmount(t *testing.T) {
	db := setupPointsDB(t)
	repo := NewPointsTransactionRepository(db)

	db.Create(&model.PointsTransaction{UserID: 1, Amount: 100, Type: "EARN"})
	db.Create(&model.PointsTransaction{UserID: 1, Amount: -50, Type: "SPEND"})
	db.Create(&model.PointsTransaction{UserID: 2, Amount: 200, Type: "EARN"})

	total, err := repo.SumAbsAmount()
	require.NoError(t, err)
	require.Equal(t, 350, total)
}

func TestPointsTransaction_SumEarnByDateRange(t *testing.T) {
	db := setupPointsDB(t)
	repo := NewPointsTransactionRepository(db)

	now := time.Now()
	db.Create(&model.PointsTransaction{UserID: 1, Amount: 100, Type: "EARN", CreatedAt: now.Add(-1 * time.Hour)})
	db.Create(&model.PointsTransaction{UserID: 1, Amount: 50, Type: "SPEND", CreatedAt: now.Add(-1 * time.Hour)})
	db.Create(&model.PointsTransaction{UserID: 1, Amount: 200, Type: "EARN", CreatedAt: now.Add(1 * time.Hour)})

	total, err := repo.SumEarnByDateRange(now.Add(-24*time.Hour), now.Add(30*time.Minute))
	require.NoError(t, err)
	require.Equal(t, int64(100), total)
}

func TestPointsTransaction_CountUsersWithPointsAbove(t *testing.T) {
	db := setupPointsDB(t)
	repo := NewPointsTransactionRepository(db)

	seedLeaderboardUsers(t, db, 1, 2, 3)
	db.Create(&model.PointsTransaction{UserID: 1, Amount: 100, Type: "EARN"})
	db.Create(&model.PointsTransaction{UserID: 2, Amount: 200, Type: "EARN"})
	db.Create(&model.PointsTransaction{UserID: 3, Amount: 50, Type: "EARN"})

	count, err := repo.CountUsersWithPointsAbove(75)
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
}

func TestPointsTransaction_AddEarn_Success(t *testing.T) {
	db := setupPointsDB(t)
	repo := NewPointsTransactionRepository(db)
	// Create user with initial balance
	db.Create(&model.User{ID: 1, PointsBalance: 100})
	// Add 50 points
	err := repo.AddEarn(1, 50, "test_source", "test_id", "Test earn")
	require.NoError(t, err)
	// Verify transaction was created
	var tx model.PointsTransaction
	db.First(&tx, "user_id = ? AND type = ?", 1, "EARN")
	require.Equal(t, 50, tx.Amount)
	require.Equal(t, 150, tx.BalanceAfter)
	// Verify user balance updated
	var user model.User
	db.First(&user, 1)
	require.Equal(t, 150, user.PointsBalance)
}

func TestPointsTransaction_AddEarn_UserNotFound(t *testing.T) {
	db := setupPointsDB(t)
	repo := NewPointsTransactionRepository(db)
	// Try to add points to non-existent user
	err := repo.AddEarn(99999, 100, "test", "test", "Test")
	require.Error(t, err)
}

// TestPointsTransaction_TopUsersByPoints_ExcludesTestAccounts 钉住 00011 的裁定：
// 测试残留账号（data_source=TEST）不进激励榜 —— dev 库曾整屏「塑链用户-001」同分并列。
// 演示账号（DEMO）必须保留：演示库若把演示用户也排除，榜单直接空掉。
func TestPointsTransaction_TopUsersByPoints_ExcludesTestAccounts(t *testing.T) {
	db := setupPointsDB(t)
	repo := NewPointsTransactionRepository(db)

	require.NoError(t, db.Create(&model.User{ID: 1, OpenID: "real-1", InviteCode: "INV1", Nickname: "真人", DataSource: model.DataSourceReal}).Error)
	require.NoError(t, db.Create(&model.User{ID: 2, OpenID: "demo:probe-1", InviteCode: "INV2", Nickname: "测试残留", DataSource: model.DataSourceTest}).Error)
	require.NoError(t, db.Create(&model.User{ID: 3, OpenID: "demo_seed_user", InviteCode: "INV3", Nickname: "演示用户", DataSource: model.DataSourceDemo}).Error)

	db.Create(&model.PointsTransaction{UserID: 1, Amount: 100, Type: "EARN"})
	db.Create(&model.PointsTransaction{UserID: 2, Amount: 900, Type: "EARN"})
	db.Create(&model.PointsTransaction{UserID: 3, Amount: 300, Type: "EARN"})

	top, err := repo.TopUsersByPoints(10)
	require.NoError(t, err)
	require.Len(t, top, 2, "TEST 账号必须被排除，DEMO 与 REAL 保留")
	require.Equal(t, uint64(3), top[0].UserID, "演示用户应排第一（900 分的测试残留已剔除）")
	require.Equal(t, float64(300), top[0].Score)
	require.Equal(t, uint64(1), top[1].UserID)
}

// TestPointsTransaction_CountAbove_SameFilterAsBoard 钉住「排名与榜单同口径」：
// 若计数不过滤 TEST，用户会看到自己排第 3、榜单上却站在第 2 ——
// 排名与榜单不一致，比没有排名更糟。
func TestPointsTransaction_CountAbove_SameFilterAsBoard(t *testing.T) {
	db := setupPointsDB(t)
	repo := NewPointsTransactionRepository(db)

	require.NoError(t, db.Create(&model.User{ID: 1, OpenID: "real-1", InviteCode: "INV1", Nickname: "真人", DataSource: model.DataSourceReal}).Error)
	require.NoError(t, db.Create(&model.User{ID: 2, OpenID: "demo:probe-1", InviteCode: "INV2", Nickname: "测试残留", DataSource: model.DataSourceTest}).Error)

	db.Create(&model.PointsTransaction{UserID: 1, Amount: 100, Type: "EARN"})
	db.Create(&model.PointsTransaction{UserID: 2, Amount: 900, Type: "EARN"})

	count, err := repo.CountUsersWithPointsAbove(0)
	require.NoError(t, err)
	require.Equal(t, int64(1), count, "900 分的 TEST 账号不该被计入「比我高的人数」")
}
