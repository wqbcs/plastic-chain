package service

// 任务中心的真实实现：进度从权威事件实时派生，领取与积分流水同事务。
//
// 第一性原理：任务进度不是一份需要维护的状态，而是核销/邀请等事实的投影。
// 因此本文件不写 user_task_progress —— 唯一落库的是「领取」这条不可重放的
// 副作用（task_claims），它和积分流水必须在同一个事务里提交。
//
// 度量口径（固定，不得由客户端上报）：
//   - orders  ：周期内 VERIFIED 订单数（ONCE 用累计 VERIFIED 数）
//   - carbon  ：周期内 VERIFIED 订单 carbon_reduction_kg 之和（ONCE 用累计减碳）
//   - streak  ：截至今日的连续投放天数（每天有 ≥1 笔 VERIFIED 订单）
//   - invite  ：周期内 invite_relations 数
//   - planet  ：按累计减碳量已解锁的星球数
//   - login   ：已登录用户恒为 1
//   - share   ：自然日内 task_shares 事实条数（客户端上报，服务端按日去重）

import (
	"fmt"
	"math"
	"time"

	"github.com/plastic-chain/backend/internal/domain/points"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/internal/service/gamification"

	"gorm.io/gorm"
)

// TaskService 是任务中心的读写契约。
type TaskService interface {
	// ListActive returns all active task definitions.
	ListActive() ([]gamification.Task, error)
	// GetDailyTasks returns DAILY task definitions.
	GetDailyTasks() ([]gamification.Task, error)
	// GetWeeklyTasks returns WEEKLY task definitions.
	GetWeeklyTasks() ([]gamification.Task, error)
	// ListProgress returns every active task with the user's current-period progress.
	ListProgress(userID uint64) ([]gamification.TaskProgress, error)
	// GetProgress returns one task with the user's current-period progress.
	GetProgress(userID uint64, taskID uint64) (*gamification.TaskProgress, error)
	// ClaimReward completes a task claim and credits points in one transaction.
	ClaimReward(userID uint64, taskID uint64) (*gamification.TaskClaimResult, error)
	// RecordShare records one share action, deduplicated per natural day.
	RecordShare(userID uint64, channel string) (*gamification.TaskShareRecordResult, error)
}

type taskService struct {
	catalog gamification.TaskCatalog
	orders  *repository.RecyclingOrderRepository
	invites *repository.InviteRelationRepository
	carbon  *repository.CarbonRepository
	points  *repository.PointsTransactionRepository
	claims  *repository.TaskClaimRepository
	shares  *repository.TaskShareRepository
	planets gamification.PlanetService
	// now 可注入，用于验证「跨周期重置」等依赖时钟的行为；生产恒为 time.Now。
	now func() time.Time
}

// NewTaskService wires the task center to its authoritative data sources.
func NewTaskService(
	catalog gamification.TaskCatalog,
	orders *repository.RecyclingOrderRepository,
	invites *repository.InviteRelationRepository,
	carbon *repository.CarbonRepository,
	points *repository.PointsTransactionRepository,
	claims *repository.TaskClaimRepository,
	shares *repository.TaskShareRepository,
	planets gamification.PlanetService,
) TaskService {
	return &taskService{
		catalog: catalog,
		orders:  orders,
		invites: invites,
		carbon:  carbon,
		points:  points,
		claims:  claims,
		shares:  shares,
		planets: planets,
		now:     time.Now,
	}
}

func (s *taskService) ListActive() ([]gamification.Task, error) {
	return s.catalog.ListActive()
}

func (s *taskService) GetDailyTasks() ([]gamification.Task, error) {
	return s.catalog.GetDailyTasks()
}

func (s *taskService) GetWeeklyTasks() ([]gamification.Task, error) {
	return s.catalog.GetWeeklyTasks()
}

func (s *taskService) ListProgress(userID uint64) ([]gamification.TaskProgress, error) {
	tasks, err := s.catalog.ListActive()
	if err != nil {
		return nil, err
	}
	now := s.now()
	claimed, err := s.claimedMap(userID, tasks, now)
	if err != nil {
		return nil, err
	}
	lifetimeCarbon, err := s.carbon.CarbonForUser(userID)
	if err != nil {
		return nil, err
	}
	out := make([]gamification.TaskProgress, 0, len(tasks))
	for i := range tasks {
		p, err := s.progressFor(userID, &tasks[i], now, lifetimeCarbon, claimed)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, nil
}

func (s *taskService) GetProgress(userID uint64, taskID uint64) (*gamification.TaskProgress, error) {
	task, err := s.catalog.ByID(taskID)
	if err != nil {
		return nil, err
	}
	now := s.now()
	claimed := map[string]bool{}
	period := taskPeriodOf(task.TaskType, now)
	if claims, err := s.claims.ListForUserInPeriods(userID, []string{period.key}); err != nil {
		return nil, err
	} else {
		for _, c := range claims {
			if c.TaskID == task.ID {
				claimed[claimKey(c.TaskID, c.PeriodKey)] = true
			}
		}
	}
	lifetimeCarbon, err := s.carbon.CarbonForUser(userID)
	if err != nil {
		return nil, err
	}
	return s.progressFor(userID, task, now, lifetimeCarbon, claimed)
}

func (s *taskService) ClaimReward(userID uint64, taskID uint64) (*gamification.TaskClaimResult, error) {
	task, err := s.catalog.ByID(taskID)
	if err != nil {
		return nil, err
	}
	now := s.now()
	period := taskPeriodOf(task.TaskType, now)
	lifetimeCarbon, err := s.carbon.CarbonForUser(userID)
	if err != nil {
		return nil, err
	}
	claimed := map[string]bool{}
	if claims, err := s.claims.ListForUserInPeriods(userID, []string{period.key}); err != nil {
		return nil, err
	} else {
		for _, c := range claims {
			if c.TaskID == task.ID {
				claimed[claimKey(c.TaskID, c.PeriodKey)] = true
			}
		}
	}
	p, err := s.progressFor(userID, task, now, lifetimeCarbon, claimed)
	if err != nil {
		return nil, err
	}
	if !p.MetricSupported {
		return nil, gamification.ErrTaskMetricUnsupported
	}
	if p.Claimed {
		return nil, gamification.ErrTaskAlreadyClaimed
	}
	if !p.Completed {
		return nil, gamification.ErrTaskNotCompleted
	}

	var balanceAfter int
	err = s.points.Transaction(func(tx *gorm.DB) error {
		inserted, err := s.claims.InsertTx(tx, &model.TaskClaim{
			UserID:       userID,
			TaskID:       task.ID,
			PeriodKey:    period.key,
			RewardPoints: task.RewardPoints,
		})
		if err != nil {
			return err
		}
		if !inserted {
			// 并发下另一个请求先插入成功：唯一索引裁决，绝不重复发奖。
			return gamification.ErrTaskAlreadyClaimed
		}
		balanceAfter, err = s.points.AddEarnTx(
			tx, userID, task.RewardPoints,
			points.SourceTaskReward,
			fmt.Sprintf("%d:%s", task.ID, period.key),
			"任务奖励："+task.Title,
		)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &gamification.TaskClaimResult{
		TaskID:       task.ID,
		PeriodKey:    period.key,
		RewardPoints: task.RewardPoints,
		BalanceAfter: balanceAfter,
		Claimed:      true,
	}, nil
}

// RecordShare 记录一次分享行为。
//
// 分享任务的周期语义固定为 DAILY（目录中任务 5），因此去重键取当天日期：
// 同一用户同一天无论点多少次分享，只产生一条事实、进度只 +1。渠道只允许
// 白名单值，避免客户端把任意字符串写进审计表。
func (s *taskService) RecordShare(userID uint64, channel string) (*gamification.TaskShareRecordResult, error) {
	if !validShareChannel(channel) {
		return nil, gamification.ErrTaskShareChannelInvalid
	}
	now := s.now()
	period := taskPeriodOf("DAILY", now)
	inserted, err := s.shares.Insert(&model.TaskShare{
		UserID:    userID,
		PeriodKey: period.key,
		Channel:   channel,
		SharedAt:  now,
	})
	if err != nil {
		return nil, err
	}
	return &gamification.TaskShareRecordResult{
		Recorded:  inserted,
		PeriodKey: period.key,
		Channel:   channel,
	}, nil
}

// validShareChannel 是分享渠道白名单，与前端分享入口一一对应。
func validShareChannel(channel string) bool {
	switch channel {
	case "wechat", "moments", "qzone", "link":
		return true
	default:
		return false
	}
}

// claimedMap loads the user's claims for every period key represented in the
// task list, keyed by (task_id, period_key).
func (s *taskService) claimedMap(userID uint64, tasks []gamification.Task, now time.Time) (map[string]bool, error) {
	keys := make([]string, 0, 4)
	seen := map[string]bool{}
	for i := range tasks {
		k := taskPeriodOf(tasks[i].TaskType, now).key
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	claims, err := s.claims.ListForUserInPeriods(userID, keys)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(claims))
	for _, c := range claims {
		out[claimKey(c.TaskID, c.PeriodKey)] = true
	}
	return out, nil
}

// progressFor derives progress for one task from authoritative events.
func (s *taskService) progressFor(
	userID uint64, task *gamification.Task, now time.Time, lifetimeCarbon float64, claimed map[string]bool,
) (*gamification.TaskProgress, error) {
	period := taskPeriodOf(task.TaskType, now)
	p := &gamification.TaskProgress{
		Task:            task,
		MetricSupported: true,
		PeriodKey:       period.key,
		PeriodEnd:       period.displayEnd,
		Claimed:         claimed[claimKey(task.ID, period.key)],
	}

	var current float64
	switch task.Metric {
	case "orders":
		if task.TaskType == "ONCE" {
			n, err := s.orders.CountByUserAndStatus(userID, "VERIFIED")
			if err != nil {
				return nil, err
			}
			current = float64(n)
		} else {
			n, _, err := s.orders.VerifiedOrderStatsForUser(userID, period.start, now)
			if err != nil {
				return nil, err
			}
			current = float64(n)
		}
	case "carbon":
		if task.TaskType == "ONCE" {
			current = lifetimeCarbon
		} else {
			_, carbonKg, err := s.orders.VerifiedOrderStatsForUser(userID, period.start, now)
			if err != nil {
				return nil, err
			}
			current = carbonKg
		}
	case "weight":
		// 「回收 X kg 塑料」必须按投递重量算。曾经这类任务挂的是 carbon 口径，
		// 2kg 塑料（PET 因子 3.06）就能点亮「回收 5kg 塑料」——标题承诺重量，
		// 实际按减碳量结算，用户被自己的减碳因子「超额」了。
		start := period.start
		if task.TaskType == "ONCE" {
			start = time.Unix(0, 0)
		}
		kg, err := s.orders.VerifiedWeightKgForUser(userID, start, now)
		if err != nil {
			return nil, err
		}
		current = kg
	case "streak":
		daysBack := int(math.Ceil(task.Target))
		if daysBack < 7 {
			daysBack = 7
		}
		today := dayStart(now)
		windowStart := today.AddDate(0, 0, -daysBack+1)
		facts, err := s.orders.DistinctVerifiedDaysForUser(userID, windowStart, now)
		if err != nil {
			return nil, err
		}
		current = float64(streakFromFacts(facts, now))
	case "invite":
		n, err := s.invites.CountByInviterInWindow(userID, period.start, now)
		if err != nil {
			return nil, err
		}
		current = float64(n)
	case "planet":
		state, err := s.planets.ListPlanets(userID, lifetimeCarbon)
		if err != nil {
			return nil, err
		}
		current = float64(state.TotalUnlocked)
	case "login":
		// 走到这里的请求已经过鉴权中间件，用户必然存在。
		current = 1
	case "share":
		n, err := s.shares.CountForUserInWindow(userID, period.start, now)
		if err != nil {
			return nil, err
		}
		current = float64(n)
	default:
		// points 等没有权威数据源：不编造，明确标记为不支持。
		p.MetricSupported = false
		current = 0
	}

	p.Current = current
	if p.MetricSupported {
		p.Completed = current >= task.Target
		if task.Target > 0 {
			p.Percent = math.Min(100, current/task.Target*100)
		}
	}
	return p, nil
}

func claimKey(taskID uint64, periodKey string) string {
	return fmt.Sprintf("%d|%s", taskID, periodKey)
}

// taskPeriod is the current window for a task type.
// start 用于查询窗口下界；displayEnd 是给用户看的本周期结束日期。
type taskPeriod struct {
	key        string
	start      time.Time
	displayEnd string
}

func taskPeriodOf(taskType string, now time.Time) taskPeriod {
	today := dayStart(now)
	switch taskType {
	case "DAILY":
		return taskPeriod{
			key:        now.Format("2006-01-02"),
			start:      today,
			displayEnd: today.Format("2006-01-02"),
		}
	case "WEEKLY":
		monday := today
		// time.Weekday: Sunday=0 ... Monday=1. 周一起算。
		offset := (int(now.Weekday()) + 6) % 7
		monday = today.AddDate(0, 0, -offset)
		isoYear, isoWeek := now.ISOWeek()
		return taskPeriod{
			key:        fmt.Sprintf("%d-W%02d", isoYear, isoWeek),
			start:      monday,
			displayEnd: monday.AddDate(0, 0, 6).Format("2006-01-02"),
		}
	case "MONTHLY":
		first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		return taskPeriod{
			key:        now.Format("2006-01"),
			start:      first,
			displayEnd: first.AddDate(0, 1, -1).Format("2006-01-02"),
		}
	default: // ONCE
		return taskPeriod{
			key:   "ONCE",
			start: time.Time{},
		}
	}
}

func dayStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// streakFromFacts counts consecutive local days with at least one verified
// order, walking backwards from today. 今天没有投放即为 0 —— 连续任务按
// 「当前仍连续」判定，不能用昨天的记录冒充今天。
func streakFromFacts(facts []time.Time, now time.Time) int {
	seen := make(map[string]bool, len(facts))
	for _, f := range facts {
		seen[f.In(now.Location()).Format("2006-01-02")] = true
	}
	streak := 0
	cursor := dayStart(now)
	for {
		if !seen[cursor.Format("2006-01-02")] {
			return streak
		}
		streak++
		cursor = cursor.AddDate(0, 0, -1)
	}
}
