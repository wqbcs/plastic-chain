package service_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/internal/ws"
)

func gxSetup(t *testing.T) (*gorm.DB, *ws.Hub) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&model.User{},
		&model.CarbonAccount{},
		&model.PointsTransaction{},
		&model.SysConfig{},
	))
	return db, newTestHub()
}

func gxSeedUser(t *testing.T, db *gorm.DB, id uint64, streakDays int, lastDate *string, totalKg float64) {
	t.Helper()
	require.NoError(t, db.Create(&model.User{
		ID: id, OpenID: fmt.Sprintf("openid_%d", id), Nickname: "u",
		PasswordHash: "x", InviteCode: fmt.Sprintf("inv_%d", id),
		StreakDays: streakDays, StreakLastDate: lastDate,
	}).Error)
	require.NoError(t, db.Create(&model.CarbonAccount{UserID: id, TotalCarbonReductionKg: totalKg}).Error)
}

// 每日首投加倍：OnRecycleVerified 仅在「今日首投」时补发加倍差额
// base*(mult-1)=50（基础分由 VerifyOrder 另行发放，不在此计）；同日重复投放不再补。
func TestGamificationDailyBonusFirstVsContinuing(t *testing.T) {
	db, hub := gxSetup(t)
	gxSeedUser(t, db, 1, 0, nil, 10)

	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	sysRepo := repository.NewSysConfigRepository(db)
	svc := service.NewGamificationService(userRepo, carbonRepo, pointsRepo, nil, nil, hub, sysRepo)

	now := time.Now()
	orderID := uint64(100)
	base := 50 // multiplier 默认 2 → 加倍差额 = base*(2-1) = 50

	// 首日首投（lastDate=nil → 视为首次）→ 补发加倍差额 50。
	require.NoError(t, svc.OnRecycleVerified(1, orderID, base, 2.0, now))
	require.Equal(t, 50, pointsCount(t, db, 1), "仅本服务发放的加倍奖励入账")
	var u model.User
	require.NoError(t, db.First(&u, 1).Error)
	require.Equal(t, 1, u.StreakDays)
	require.NotNil(t, u.StreakLastDate)
	center, err := svc.ListForUser(1)
	require.NoError(t, err)
	require.True(t, center.TodayDoubled, "中心页应显示今日已加倍")

	// 当日再次投放：todayDoubled 已为 true，不再补加倍差额。
	require.NoError(t, svc.OnRecycleVerified(1, orderID+1, base, 2.0, now))
	require.Equal(t, 50, pointsCount(t, db, 1), "同日重复投放无新增加倍奖励")
}

// streak 跨日续算 + 断签归 1。
func TestGamificationStreakContinueAndBreak(t *testing.T) {
	db, hub := gxSetup(t)
	yesterday := serverDateStrLocal(time.Now().AddDate(0, 0, -1))
	gxSeedUser(t, db, 1, 5, &yesterday, 10)

	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	sysRepo := repository.NewSysConfigRepository(db)
	svc := service.NewGamificationService(userRepo, carbonRepo, pointsRepo, nil, nil, hub, sysRepo)

	// 今日投放：昨日 → 续算 6
	require.NoError(t, svc.OnRecycleVerified(1, 200, 10, 1.0, time.Now()))
	var u model.User
	require.NoError(t, db.First(&u, 1).Error)
	require.Equal(t, 6, u.StreakDays)

	// 模拟「更早之前」投放（lastDate 设为 3 天前）→ 断签归 1
	threeDaysAgo := serverDateStrLocal(time.Now().AddDate(0, 0, -3))
	require.NoError(t, userRepo.Update(1, map[string]interface{}{"streak_last_date": threeDaysAgo}))
	require.NoError(t, svc.OnRecycleVerified(1, 201, 10, 1.0, time.Now()))
	require.NoError(t, db.First(&u, 1).Error)
	require.Equal(t, 1, u.StreakDays)
}

// 等级跨越：从 L1(10kg) 投到 L2(>=20) 应触发 LEVEL_UP 且 badge_level 提升。
func TestGamificationLevelCrossing(t *testing.T) {
	db, hub := gxSetup(t)
	gxSeedUser(t, db, 1, 0, nil, 10) // L1

	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	sysRepo := repository.NewSysConfigRepository(db)
	svc := service.NewGamificationService(userRepo, carbonRepo, pointsRepo, nil, nil, hub, sysRepo)

	// 投 11kg → 总 21 → 跨越 L2 阈值(50? 否)。21 仍 < 50 → 仍是 L1。
	require.NoError(t, svc.OnRecycleVerified(1, 300, 10, 11.0, time.Now()))
	center, err := svc.ListForUser(1)
	require.NoError(t, err)
	require.Equal(t, "L1 减塑新星", center.Level)

	// 直接构造一笔大投放使总碳 > 50 → L2
	gxSeedUser(t, db, 2, 0, nil, 49)
	svc2 := service.NewGamificationService(userRepo, carbonRepo, pointsRepo, nil, nil, hub, sysRepo)
	require.NoError(t, svc2.OnRecycleVerified(2, 301, 10, 5.0, time.Now())) // 49+5=54 → L2
	center2, err := svc2.ListForUser(2)
	require.NoError(t, err)
	require.Equal(t, "L2 环保卫士", center2.Level)
	require.Equal(t, "SILVER", center2.BadgeLevel)
}

// 里程碑：总碳 ≥ 50kg 时中心页 Milestones[0] 应为 Reached。
// 注意：OnRecycleVerified 在 VerifyOrder 已写入碳量后调用，故直接以 post-verify
// 的累计值作为种子（此处 53kg 已跨越首个里程碑 50）。
func TestGamificationMilestoneCrossing(t *testing.T) {
	db, hub := gxSetup(t)
	gxSeedUser(t, db, 1, 0, nil, 53)

	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	sysRepo := repository.NewSysConfigRepository(db)
	svc := service.NewGamificationService(userRepo, carbonRepo, pointsRepo, nil, nil, hub, sysRepo)

	// 不应报错（仅触发 MILESTONE 广播，无副作用断言）。
	require.NoError(t, svc.OnRecycleVerified(1, 400, 10, 5.0, time.Now()))
	center, err := svc.ListForUser(1)
	require.NoError(t, err)
	require.True(t, center.Milestones[0].Reached, "累计 53kg ≥ 首个里程碑 50kg")
}

// 徽章合并：本地 streak_recycler 徽章与 badgeSvc 结果并集。
func TestGamificationBadgeMerge(t *testing.T) {
	db, hub := gxSetup(t)
	gxSeedUser(t, db, 1, 0, nil, 10)

	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	sysRepo := repository.NewSysConfigRepository(db)
	// 用一个空 badgeSvc（Compute 返回空），验证 streak 徽章仍被合并。
	svc := service.NewGamificationService(userRepo, carbonRepo, pointsRepo, nil, nil, hub, sysRepo)

	center, err := svc.ListForUser(1)
	require.NoError(t, err)
	names := map[string]bool{}
	for _, b := range center.Badges {
		names[b.Key] = true
	}
	require.True(t, names["streak_recycler"], "streak_recycler 徽章应被合并")
}

func pointsCount(t *testing.T, db *gorm.DB, userID uint64) int {
	t.Helper()
	var rows []model.PointsTransaction
	require.NoError(t, db.Where("user_id = ?", userID).Find(&rows).Error)
	sum := 0
	for _, r := range rows {
		sum += r.Amount
	}
	return sum
}

func serverDateStrLocal(t time.Time) string {
	return t.In(time.FixedZone("UTC+8", 8*3600)).Format("2006-01-02")
}

func TestGamificationEmit_Success(t *testing.T) {
	db, hub := gxSetup(t)
	gxSeedUser(t, db, 1, 0, nil, 10)

	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	sysRepo := repository.NewSysConfigRepository(db)
	svc := service.NewGamificationService(userRepo, carbonRepo, pointsRepo, nil, nil, hub, sysRepo)

	// Emit should not error even with nil payload
	err := svc.Emit("test_event", 1, nil)
	require.NoError(t, err)
}

func TestGamificationEmit_WithPayload(t *testing.T) {
	db, hub := gxSetup(t)
	gxSeedUser(t, db, 1, 0, nil, 10)

	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	sysRepo := repository.NewSysConfigRepository(db)
	svc := service.NewGamificationService(userRepo, carbonRepo, pointsRepo, nil, nil, hub, sysRepo)

	payload := map[string]interface{}{"key": "value", "count": 42}
	err := svc.Emit("badge_earned", 1, payload)
	require.NoError(t, err)
}
