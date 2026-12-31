package service

// 任务中心真实行为测试：进度必须来自核销/邀请事实，领取必须与积分流水同事务。
//
// 这里用真实 sqlite（而非 mock）跑 repository + service + 事务。原因：本轮的
// 核心风险不是「算得对不对」，而是「领取记录与积分流水会不会半截提交」——
// mock 仓储恰好会把这类跨层事务问题全部掩盖。

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/internal/service/gamification"
)

type taskHarness struct {
	db      *gorm.DB
	svc     TaskService
	orders  *repository.RecyclingOrderRepository
	invites *repository.InviteRelationRepository
	carbon  *repository.CarbonRepository
	points  *repository.PointsTransactionRepository
	claims  *repository.TaskClaimRepository
	shares  *repository.TaskShareRepository
}

func newTaskHarness(t *testing.T) *taskHarness {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	// 单一连接：":memory:" 每个连接都是独立空库；同时把 DB 操作串行化，
	// 让并发双领取测试压的是事务/唯一索引语义，而不是 sqlite 的锁等待。
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)

	require.NoError(t, db.AutoMigrate(
		&model.User{},
		&model.CarbonAccount{},
		&model.RecyclingOrder{},
		&model.InviteRelation{},
		&model.PointsTransaction{},
		&model.TaskClaim{},
		&model.TaskShare{},
	))

	h := &taskHarness{
		db:      db,
		orders:  repository.NewRecyclingOrderRepository(db),
		invites: repository.NewInviteRelationRepository(db),
		carbon:  repository.NewCarbonRepository(db),
		points:  repository.NewPointsTransactionRepository(db),
		claims:  repository.NewTaskClaimRepository(db),
		shares:  repository.NewTaskShareRepository(db),
	}
	h.svc = NewTaskService(
		gamification.NewTaskCatalog(), h.orders, h.invites, h.carbon, h.points, h.claims, h.shares,
		gamification.NewPlanetService(),
	)
	return h
}

// TestTaskListProgress_RepoErrorPropagates pins the progress-list failure contract:
// with a closed SQL handle the claim/carbon repo query fails and ListProgress must
// return the error with a nil slice, not a zeroed successful progress board.
func TestTaskListProgress_RepoErrorPropagates(t *testing.T) {
	h := newTaskHarness(t)
	sqlDB, err := h.db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	rows, err := h.svc.ListProgress(1)
	require.Error(t, err, "expected repo query error to propagate")
	require.Nil(t, rows)
}

func (h *taskHarness) fixNow(at time.Time) {
	h.svc.(*taskService).now = func() time.Time { return at }
}

func (h *taskHarness) seedUser(t *testing.T, openID string, balance int) *model.User {
	t.Helper()
	u := &model.User{OpenID: openID, Nickname: "task-user", PointsBalance: balance}
	require.NoError(t, h.db.Create(u).Error)
	return u
}

// seedVerified places a VERIFIED order whose created_at is exactly `at`.
func (h *taskHarness) seedVerified(t *testing.T, userID uint64, at time.Time, carbonKg float64) {
	t.Helper()
	require.NoError(t, h.db.Create(&model.RecyclingOrder{
		UserId:              userID,
		MaterialType:        "PET",
		WeightKg:            1,
		CarbonReductionKg:   carbonKg,
		VerifyCode:          fmt.Sprintf("VC-%d", at.UnixNano()),
		VerifyCodeExpiresAt: at.Add(time.Hour),
		Status:              "VERIFIED",
		CreatedAt:           at,
		UpdatedAt:           at,
	}).Error)
}

func findTask(t *testing.T, items []gamification.TaskProgress, id uint64) gamification.TaskProgress {
	t.Helper()
	for _, p := range items {
		if p.Task.ID == id {
			return p
		}
	}
	t.Fatalf("task %d not found in progress list", id)
	return gamification.TaskProgress{}
}

func TestTaskProgress_EmptyDataIsZeroNotNil(t *testing.T) {
	h := newTaskHarness(t)
	u := h.seedUser(t, "open-empty", 0)

	items, err := h.svc.ListProgress(u.ID)
	require.NoError(t, err)
	require.Len(t, items, 14, "必须返回全部 14 个活跃任务")

	p1 := findTask(t, items, 1)
	require.Equal(t, float64(0), p1.Current, "没有核销记录时进度必须是 0")
	require.False(t, p1.Completed)
	require.True(t, p1.MetricSupported)

	// share 有权威事实来源（task_shares），未分享时进度为 0 而非「不支持」。
	p5 := findTask(t, items, 5)
	require.True(t, p5.MetricSupported, "share 已有去重事实来源，metric_supported 必须为 true")
	require.Equal(t, float64(0), p5.Current, "没分享过时进度必须是 0")
	require.False(t, p5.Completed)

	// 登录用户存在即完成首次登录（ONCE）。
	p30 := findTask(t, items, 30)
	require.True(t, p30.Completed)
	require.Equal(t, float64(1), p30.Current)
}

func TestTaskProgress_WindowedFactsAndLifetimeMetrics(t *testing.T) {
	h := newTaskHarness(t)
	now := time.Date(2026, 11, 6, 10, 0, 0, 0, time.Local)
	h.fixNow(now)
	u := h.seedUser(t, "open-window", 0)

	day := dayStart(now)
	// 周期内 2 笔已核销，合计减碳 5kg。
	h.seedVerified(t, u.ID, day.Add(9*time.Hour), 2)
	h.seedVerified(t, u.ID, day.Add(10*time.Hour), 3)
	// 未核销与周期外的记录都不得计入。
	require.NoError(t, h.db.Create(&model.RecyclingOrder{
		UserId: u.ID, MaterialType: "PET", WeightKg: 1, CarbonReductionKg: 9,
		VerifyCode: "VC-pending", VerifyCodeExpiresAt: now.Add(time.Hour),
		Status: "PENDING_VERIFY", CreatedAt: now, UpdatedAt: now,
	}).Error)
	h.seedVerified(t, u.ID, now.AddDate(0, 0, -40), 7)

	require.NoError(t, h.db.Create(&model.CarbonAccount{
		UserID: u.ID, TotalCarbonReductionKg: 12,
	}).Error)

	items, err := h.svc.ListProgress(u.ID)
	require.NoError(t, err)

	// 日减碳 1kg：当前周期 5kg。
	p2 := findTask(t, items, 2)
	require.Equal(t, float64(5), p2.Current)
	require.True(t, p2.Completed)

	// 本周回收 3 次：只有周期内 2 次。
	p11 := findTask(t, items, 11)
	require.Equal(t, float64(2), p11.Current)
	require.False(t, p11.Completed)

	// ONCE 首次回收按累计已核销次数（3 笔，含 40 天前那笔）。
	p31 := findTask(t, items, 31)
	require.Equal(t, float64(3), p31.Current)
	require.True(t, p31.Completed)

	// ONCE 减碳 100kg 用累计减碳账户（12kg）。
	p32 := findTask(t, items, 32)
	require.Equal(t, float64(12), p32.Current)

	// 星球任务按累计减碳 12kg → 解锁水星（10kg）。
	p22 := findTask(t, items, 22)
	require.Equal(t, float64(1), p22.Current)
	require.True(t, p22.Completed)
}

func TestTaskProgress_StreakCountsConsecutiveDaysEndingToday(t *testing.T) {
	h := newTaskHarness(t)
	now := time.Date(2026, 11, 6, 10, 0, 0, 0, time.Local)
	h.fixNow(now)
	u := h.seedUser(t, "open-streak", 0)

	day := dayStart(now)
	// 今天、昨天、前天各一笔 → 连续 3 天。
	h.seedVerified(t, u.ID, day.Add(9*time.Hour), 1)
	h.seedVerified(t, u.ID, day.AddDate(0, 0, -1).Add(9*time.Hour), 1)
	h.seedVerified(t, u.ID, day.AddDate(0, 0, -2).Add(9*time.Hour), 1)
	// 第 4 天前有记录，但第 3 天缺失 → 不应把连续天数算成 4。
	h.seedVerified(t, u.ID, day.AddDate(0, 0, -4).Add(9*time.Hour), 1)

	items, err := h.svc.ListProgress(u.ID)
	require.NoError(t, err)
	p3 := findTask(t, items, 3)
	require.Equal(t, float64(3), p3.Current)
	require.True(t, p3.Completed)
}

func TestTaskProgress_StreakRequiresToday(t *testing.T) {
	h := newTaskHarness(t)
	now := time.Date(2026, 11, 6, 10, 0, 0, 0, time.Local)
	h.fixNow(now)
	u := h.seedUser(t, "open-streak-gap", 0)

	// 只有昨天和前天的记录：今天没投放，当前连续天数必须是 0。
	day := dayStart(now)
	h.seedVerified(t, u.ID, day.AddDate(0, 0, -1).Add(9*time.Hour), 1)
	h.seedVerified(t, u.ID, day.AddDate(0, 0, -2).Add(9*time.Hour), 1)

	items, err := h.svc.ListProgress(u.ID)
	require.NoError(t, err)
	p3 := findTask(t, items, 3)
	require.Equal(t, float64(0), p3.Current, "今天没有投放，连续天数不能沿用昨天的")
	require.False(t, p3.Completed)
}

func TestTaskProgress_WeeklyInviteWindow(t *testing.T) {
	h := newTaskHarness(t)
	now := time.Date(2026, 11, 6, 10, 0, 0, 0, time.Local) // 周五，本周从 11-02 起
	h.fixNow(now)
	u := h.seedUser(t, "open-invite", 0)

	for i := 0; i < 2; i++ {
		require.NoError(t, h.db.Create(&model.InviteRelation{
			InviterID: u.ID, InviteeID: uint64(100 + i), Status: "PENDING",
			InviteCode: fmt.Sprintf("INV-%d", i),
			CreatedAt:  now.Add(-time.Hour), UpdatedAt: now,
		}).Error)
	}
	// 上周的邀请不得计入本周任务。
	require.NoError(t, h.db.Create(&model.InviteRelation{
		InviterID: u.ID, InviteeID: 200, Status: "PENDING", InviteCode: "INV-old",
		CreatedAt: now.AddDate(0, 0, -10), UpdatedAt: now,
	}).Error)

	items, err := h.svc.ListProgress(u.ID)
	require.NoError(t, err)
	p12 := findTask(t, items, 12)
	require.Equal(t, float64(2), p12.Current)
	require.True(t, p12.Completed)
}

func TestTaskClaim_SuccessWritesClaimAndLedger(t *testing.T) {
	h := newTaskHarness(t)
	now := time.Date(2026, 11, 6, 10, 0, 0, 0, time.Local)
	h.fixNow(now)
	u := h.seedUser(t, "open-claim", 0)
	h.seedVerified(t, u.ID, dayStart(now).Add(9*time.Hour), 1)

	result, err := h.svc.ClaimReward(u.ID, 1)
	require.NoError(t, err)
	require.Equal(t, 50, result.RewardPoints)
	require.Equal(t, 50, result.BalanceAfter)
	require.Equal(t, "2026-11-06", result.PeriodKey)
	require.True(t, result.Claimed)

	var claims int64
	require.NoError(t, h.db.Model(&model.TaskClaim{}).Where("user_id = ?", u.ID).Count(&claims).Error)
	require.Equal(t, int64(1), claims)

	var ledger int64
	require.NoError(t, h.db.Model(&model.PointsTransaction{}).
		Where("user_id = ? AND source_type = ?", u.ID, "TASK_REWARD").Count(&ledger).Error)
	require.Equal(t, int64(1), ledger)

	var user model.User
	require.NoError(t, h.db.First(&user, u.ID).Error)
	require.Equal(t, 50, user.PointsBalance)

	// 同一周期重复领取必须被拒，且不得再发一分钱。
	_, err = h.svc.ClaimReward(u.ID, 1)
	require.ErrorIs(t, err, gamification.ErrTaskAlreadyClaimed)
	require.NoError(t, h.db.Model(&model.PointsTransaction{}).
		Where("user_id = ? AND source_type = ?", u.ID, "TASK_REWARD").Count(&ledger).Error)
	require.Equal(t, int64(1), ledger)
	require.NoError(t, h.db.First(&user, u.ID).Error)
	require.Equal(t, 50, user.PointsBalance)
}

func TestTaskClaim_NotCompleted(t *testing.T) {
	h := newTaskHarness(t)
	h.fixNow(time.Date(2026, 11, 6, 10, 0, 0, 0, time.Local))
	u := h.seedUser(t, "open-not-done", 0)

	_, err := h.svc.ClaimReward(u.ID, 1)
	require.ErrorIs(t, err, gamification.ErrTaskNotCompleted)

	// share 任务在没有上报记录时同样未完成：不能凭 0 进度领取。
	_, err = h.svc.ClaimReward(u.ID, 5)
	require.ErrorIs(t, err, gamification.ErrTaskNotCompleted)

	var claims int64
	require.NoError(t, h.db.Model(&model.TaskClaim{}).Count(&claims).Error)
	require.Equal(t, int64(0), claims, "被拒绝的领取不得留下任何记录")
}

// 分享上报：真实动作后才算完成；同一天重复上报只保留一条事实，次日重置。
func TestTaskRecordShare_DailyDedupAndProgress(t *testing.T) {
	h := newTaskHarness(t)
	day1 := time.Date(2026, 11, 6, 10, 0, 0, 0, time.Local)
	h.fixNow(day1)
	u := h.seedUser(t, "open-share", 0)

	res, err := h.svc.RecordShare(u.ID, "wechat")
	require.NoError(t, err)
	require.True(t, res.Recorded)
	require.Equal(t, "2026-11-06", res.PeriodKey)

	items, err := h.svc.ListProgress(u.ID)
	require.NoError(t, err)
	p5 := findTask(t, items, 5)
	require.True(t, p5.MetricSupported)
	require.Equal(t, float64(1), p5.Current)
	require.True(t, p5.Completed, "分享 1 次即完成当日分享任务")

	// 同日重复上报：不新增事实，进度仍为 1。
	res, err = h.svc.RecordShare(u.ID, "moments")
	require.NoError(t, err)
	require.False(t, res.Recorded, "同一自然日只允许一条分享事实")
	var count int64
	require.NoError(t, h.db.Model(&model.TaskShare{}).Count(&count).Error)
	require.Equal(t, int64(1), count)

	// 次日重置：新周期可再记一次。
	h.fixNow(day1.AddDate(0, 0, 1))
	res, err = h.svc.RecordShare(u.ID, "qzone")
	require.NoError(t, err)
	require.True(t, res.Recorded)
	require.Equal(t, "2026-11-07", res.PeriodKey)
}

// 非法渠道必须被拒绝，且不写任何事实。
func TestTaskRecordShare_InvalidChannel(t *testing.T) {
	h := newTaskHarness(t)
	h.fixNow(time.Date(2026, 11, 6, 10, 0, 0, 0, time.Local))
	u := h.seedUser(t, "open-share-bad", 0)

	_, err := h.svc.RecordShare(u.ID, "sms")
	require.ErrorIs(t, err, gamification.ErrTaskShareChannelInvalid)

	var count int64
	require.NoError(t, h.db.Model(&model.TaskShare{}).Count(&count).Error)
	require.Equal(t, int64(0), count)
}

func TestTaskClaim_ConcurrentDoubleClaimOnlyOneWins(t *testing.T) {
	h := newTaskHarness(t)
	now := time.Date(2026, 11, 6, 10, 0, 0, 0, time.Local)
	h.fixNow(now)
	u := h.seedUser(t, "open-race", 0)
	h.seedVerified(t, u.ID, dayStart(now).Add(9*time.Hour), 1)

	const workers = 4
	var wg sync.WaitGroup
	gate := make(chan struct{})
	results := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-gate
			_, err := h.svc.ClaimReward(u.ID, 1)
			results <- err
		}()
	}
	close(gate)
	wg.Wait()
	close(results)

	success, already := 0, 0
	for err := range results {
		switch {
		case err == nil:
			success++
		case errors.Is(err, gamification.ErrTaskAlreadyClaimed):
			already++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	require.Equal(t, 1, success, "并发领取必须只有一个成功")
	require.Equal(t, workers-1, already)

	var claims int64
	require.NoError(t, h.db.Model(&model.TaskClaim{}).Where("user_id = ?", u.ID).Count(&claims).Error)
	require.Equal(t, int64(1), claims)

	var ledger int64
	require.NoError(t, h.db.Model(&model.PointsTransaction{}).
		Where("user_id = ? AND source_type = ?", u.ID, "TASK_REWARD").Count(&ledger).Error)
	require.Equal(t, int64(1), ledger)

	var user model.User
	require.NoError(t, h.db.First(&user, u.ID).Error)
	require.Equal(t, 50, user.PointsBalance, "重复领取绝不能重复发奖")
}

func TestTaskClaim_ResetsInNextPeriod(t *testing.T) {
	h := newTaskHarness(t)
	day1 := time.Date(2026, 11, 6, 10, 0, 0, 0, time.Local)
	h.fixNow(day1)
	u := h.seedUser(t, "open-reset", 0)
	h.seedVerified(t, u.ID, dayStart(day1).Add(9*time.Hour), 1)

	_, err := h.svc.ClaimReward(u.ID, 1)
	require.NoError(t, err)

	// 第二天：每日任务必须回到未领取、进度 0（新周期重新开始）。
	day2 := day1.AddDate(0, 0, 1)
	h.fixNow(day2)
	items, err := h.svc.ListProgress(u.ID)
	require.NoError(t, err)
	p1 := findTask(t, items, 1)
	require.Equal(t, "2026-11-07", p1.PeriodKey)
	require.False(t, p1.Claimed, "跨周期必须重置领取状态")
	require.Equal(t, float64(0), p1.Current, "新周期没有核销记录，进度归零")
	require.False(t, p1.Completed)

	// 新周期完成后再领取应再次成功（ONCE 任务不受影响）。
	h.seedVerified(t, u.ID, dayStart(day2).Add(9*time.Hour), 1)
	result, err := h.svc.ClaimReward(u.ID, 1)
	require.NoError(t, err)
	require.Equal(t, 100, result.BalanceAfter, "两个周期各发一次 50 分")
}

// 星球解锁是累计事实：必须是 ONCE，不能按月重置后重复领取 1000 分。
func TestTaskClaim_PlanetTaskIsOnceNotMonthly(t *testing.T) {
	h := newTaskHarness(t)
	day1 := time.Date(2026, 11, 6, 10, 0, 0, 0, time.Local)
	h.fixNow(day1)
	u := h.seedUser(t, "open-planet-once", 0)
	require.NoError(t, h.db.Create(&model.CarbonAccount{
		UserID: u.ID, TotalCarbonReductionKg: 12,
	}).Error)

	_, err := h.svc.ClaimReward(u.ID, 22)
	require.NoError(t, err)

	// 下个月同一用户：ONCE 任务不得再次领取。
	h.fixNow(day1.AddDate(0, 1, 0))
	_, err = h.svc.ClaimReward(u.ID, 22)
	require.ErrorIs(t, err, gamification.ErrTaskAlreadyClaimed,
		"星球任务按月重置会让用户每月白拿 1000 分")

	var claims int64
	require.NoError(t, h.db.Model(&model.TaskClaim{}).
		Where("user_id = ? AND task_id = ?", u.ID, 22).Count(&claims).Error)
	require.Equal(t, int64(1), claims)
}

func TestTaskPeriodKeys(t *testing.T) {
	at := time.Date(2026, 11, 6, 10, 0, 0, 0, time.Local) // 周五

	daily := taskPeriodOf("DAILY", at)
	require.Equal(t, "2026-11-06", daily.key)
	require.Equal(t, "2026-11-06", daily.start.Format("2006-01-02"))

	weekly := taskPeriodOf("WEEKLY", at)
	require.Equal(t, "2026-W45", weekly.key)
	require.Equal(t, "2026-11-02", weekly.start.Format("2006-01-02"), "周任务必须从周一起算")
	require.Equal(t, "2026-11-08", weekly.displayEnd)

	monthly := taskPeriodOf("MONTHLY", at)
	require.Equal(t, "2026-11", monthly.key)
	require.Equal(t, "2026-11-01", monthly.start.Format("2006-01-02"))
	require.Equal(t, "2026-11-30", monthly.displayEnd)

	once := taskPeriodOf("ONCE", at)
	require.Equal(t, "ONCE", once.key)
}

// 「回收 5kg 塑料」必须按重量结算，不能借碳减排因子「超额」完成。
//
// 历史缺陷：任务 4 挂的是 carbon 口径（Target 5），而 PET 因子 3.06 ——
// 用户当天只投了 2kg 塑料就差 6.12kg 减碳，任务直接点亮，标题写着「回收 5kg」。
// 这条测试把两个口径钉死：减碳任务看 carbon，重量任务看 weight，互不代算。
func TestTaskProgress_WeightMetricIsNotCarbonMetric(t *testing.T) {
	h := newTaskHarness(t)
	u := h.seedUser(t, "open-weight", 0)

	at := time.Date(2026, 11, 4, 10, 30, 0, 0, time.Local)
	// 2kg PET，伴随 6.12kg 减碳（3.06 因子）。
	require.NoError(t, h.db.Create(&model.RecyclingOrder{
		UserId:              u.ID,
		MaterialType:        "PET",
		WeightKg:            2,
		CarbonReductionKg:   6.12,
		VerifyCode:          "VC-WEIGHT-1",
		VerifyCodeExpiresAt: at.Add(time.Hour),
		Status:              "VERIFIED",
		CreatedAt:           at,
		UpdatedAt:           at,
	}).Error)
	h.svc.(*taskService).now = func() time.Time { return at }

	items, err := h.svc.ListProgress(u.ID)
	require.NoError(t, err)

	dailyCarbon := findTask(t, items, 2) // 日减碳1kg
	require.Equal(t, 6.12, dailyCarbon.Current, "减碳任务按 carbon_reduction_kg 结算")
	require.True(t, dailyCarbon.Completed)

	dailyWeight := findTask(t, items, 4) // 回收5kg塑料
	require.Equal(t, 2.0, dailyWeight.Current, "重量任务按 weight_kg 结算，不能被减碳量顶替")
	require.False(t, dailyWeight.Completed, "2kg 塑料不算完成 5kg 回收")
}
