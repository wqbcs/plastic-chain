package gamification

import "errors"

// 任务中心领域定义（纯静态目录，无 I/O）。
//
// 这里只回答「有哪些任务」。任务进度、领取与发奖是真实业务行为，位于
// internal/service/task_service.go —— 它们必须读核销记录、写领取表并和积分
// 流水同事务，不能留在这个无外部依赖的领域包里。
//
// 历史教训：本文件原先把 GetProgress/UpdateProgress/ClaimReward 写成恒 0 /
// 空实现的假方法，handler 却把它们当真实结果返回。现在把「定义」与「执行」
// 分开后，任何缺失的实现都会在编译期暴露，而不是变成对外撒谎的 200。

// 任务领域的可判定错误。handler 依据这些哨兵值映射 HTTP 状态码。
var (
	// ErrTaskNotFound 任务 ID 不在目录中。
	ErrTaskNotFound = errors.New("gamification: task not found")
	// ErrTaskMetricUnsupported 该任务的进度口径没有权威数据源（如 share），
	// 不允许编造进度，也不允许领取。
	ErrTaskMetricUnsupported = errors.New("gamification: task metric not supported")
	// ErrTaskNotCompleted 当前周期进度尚未达到目标。
	ErrTaskNotCompleted = errors.New("gamification: task not completed")
	// ErrTaskAlreadyClaimed 同一用户同一任务同一周期已领取过奖励。
	ErrTaskAlreadyClaimed = errors.New("gamification: task already claimed")
	// ErrTaskShareChannelInvalid 分享渠道不在允许的白名单内。
	ErrTaskShareChannelInvalid = errors.New("gamification: invalid share channel")
)

// Task defines a reusable challenge for users.
type Task struct {
	ID           uint64  `json:"id"`
	Title        string  `json:"title"`
	Description  string  `json:"description"`
	TaskType     string  `json:"task_type"` // DAILY, WEEKLY, MONTHLY, ONCE
	Metric       string  `json:"metric"`    // carbon, orders, streak, invite, planet, login, share
	Target       float64 `json:"target"`
	RewardPoints int     `json:"reward_points"`
	IsActive     bool    `json:"is_active"`
}

// TaskProgress 是「某任务在某周期内对某用户的真实进度」。
//
// MetricSupported=false 表示该任务的度量口径没有权威数据源（share 至今没有
// 任何埋点）。此时 Current 恒为 0 且不得渲染成「0% 进度」——前端必须显示
// 「暂未开放」，否则就是把「没数据」伪装成「没做」。
type TaskProgress struct {
	Task            *Task   `json:"task"`
	Current         float64 `json:"current"`
	Completed       bool    `json:"completed"`
	Claimed         bool    `json:"claimed"`
	Percent         float64 `json:"percent"`
	MetricSupported bool    `json:"metric_supported"`
	PeriodKey       string  `json:"period_key"`
	PeriodEnd       string  `json:"period_end"`
	RestartAt       string  `json:"restart_at,omitempty"`
}

// TaskShareRecordResult 是分享上报回执。
//
// Recorded=false 表示本自然日已有分享记录（重复上报被唯一索引忽略），
// 不是失败：客户端无需重试，进度也不会因此增加。
type TaskShareRecordResult struct {
	Recorded  bool   `json:"recorded"`
	PeriodKey string `json:"period_key"`
	Channel   string `json:"channel"`
}

// TaskClaimResult 是领取成功后的回执：奖励多少、余额变成多少。
type TaskClaimResult struct {
	TaskID       uint64 `json:"task_id"`
	PeriodKey    string `json:"period_key"`
	RewardPoints int    `json:"reward_points"`
	BalanceAfter int    `json:"balance_after"`
	Claimed      bool   `json:"claimed"`
}

// TaskCatalog 是任务定义的只读目录。
type TaskCatalog interface {
	// ListActive returns all active tasks.
	ListActive() ([]Task, error)
	// GetDailyTasks returns tasks with DAILY type.
	GetDailyTasks() ([]Task, error)
	// GetWeeklyTasks returns tasks with WEEKLY type.
	GetWeeklyTasks() ([]Task, error)
	// ByID returns a task definition, or ErrTaskNotFound.
	ByID(taskID uint64) (*Task, error)
}

type taskCatalog struct {
	tasks []Task
}

// NewTaskCatalog creates a task catalog with the built-in task definitions.
func NewTaskCatalog() TaskCatalog {
	return &taskCatalog{
		tasks: []Task{
			// Daily tasks
			// 与 ONCE 的「完成首次回收」(ID 31) 曾完全同题同述，屏上两张卡长得一样、
			// 奖励却一个 50 一个 200，学生会以为其中一张是重复的 bug。这里把它
			// 限制成「今天」的首单：可每天刷新，语义与终身一次的首单不同。
			{ID: 1, Title: "今日首次回收", Description: "今天完成第一次塑料回收", TaskType: "DAILY", Metric: "orders", Target: 1, RewardPoints: 50, IsActive: true},
			{ID: 2, Title: "日减碳1kg", Description: "单日减碳达到1公斤", TaskType: "DAILY", Metric: "carbon", Target: 1, RewardPoints: 30, IsActive: true},
			{ID: 3, Title: "连续投放3天", Description: "连续3天进行塑料回收", TaskType: "DAILY", Metric: "streak", Target: 3, RewardPoints: 100, IsActive: true},
			{ID: 4, Title: "回收5kg塑料", Description: "单日回收5公斤塑料", TaskType: "DAILY", Metric: "weight", Target: 5, RewardPoints: 80, IsActive: true},
			{ID: 5, Title: "分享给好友", Description: "分享你的减碳成果给好友", TaskType: "DAILY", Metric: "share", Target: 1, RewardPoints: 20, IsActive: true},

			// Weekly tasks
			{ID: 10, Title: "周减碳10kg", Description: "本周减碳达到10公斤", TaskType: "WEEKLY", Metric: "carbon", Target: 10, RewardPoints: 200, IsActive: true},
			{ID: 11, Title: "回收3次", Description: "本周完成3次回收", TaskType: "WEEKLY", Metric: "orders", Target: 3, RewardPoints: 150, IsActive: true},
			{ID: 12, Title: "邀请2位好友", Description: "本周邀请2位新朋友加入", TaskType: "WEEKLY", Metric: "invite", Target: 2, RewardPoints: 300, IsActive: true},

			// Monthly tasks
			{ID: 20, Title: "月减碳50kg", Description: "本月减碳达到50公斤", TaskType: "MONTHLY", Metric: "carbon", Target: 50, RewardPoints: 500, IsActive: true},
			{ID: 21, Title: "回收10次", Description: "本月完成10次回收", TaskType: "MONTHLY", Metric: "orders", Target: 10, RewardPoints: 400, IsActive: true},
			// 星球解锁是一次性事实（累计减碳单调不减）。此前误标为 MONTHLY，
			// 导致解锁水星后每个月都能再领 1000 分——一个可无限重复的刷分口。
			{ID: 22, Title: "解锁第一颗星球", Description: "解锁水星", TaskType: "ONCE", Metric: "planet", Target: 1, RewardPoints: 1000, IsActive: true},

			// One-time tasks
			{ID: 30, Title: "首次登录", Description: "完成注册并首次登录", TaskType: "ONCE", Metric: "login", Target: 1, RewardPoints: 100, IsActive: true},
			{ID: 31, Title: "完成首次回收", Description: "完成第一次塑料回收", TaskType: "ONCE", Metric: "orders", Target: 1, RewardPoints: 200, IsActive: true},
			{ID: 32, Title: "减碳100kg", Description: "累计减碳达到100公斤", TaskType: "ONCE", Metric: "carbon", Target: 100, RewardPoints: 1000, IsActive: true},
		},
	}
}

func (s *taskCatalog) ListActive() ([]Task, error) {
	result := make([]Task, 0, len(s.tasks))
	for _, t := range s.tasks {
		if t.IsActive {
			result = append(result, t)
		}
	}
	return result, nil
}

func (s *taskCatalog) GetDailyTasks() ([]Task, error) {
	return s.byType("DAILY"), nil
}

func (s *taskCatalog) GetWeeklyTasks() ([]Task, error) {
	return s.byType("WEEKLY"), nil
}

func (s *taskCatalog) ByID(taskID uint64) (*Task, error) {
	for i := range s.tasks {
		if s.tasks[i].ID == taskID {
			t := s.tasks[i]
			return &t, nil
		}
	}
	return nil, ErrTaskNotFound
}

func (s *taskCatalog) byType(taskType string) []Task {
	result := make([]Task, 0)
	for _, t := range s.tasks {
		if t.TaskType == taskType && t.IsActive {
			result = append(result, t)
		}
	}
	return result
}
