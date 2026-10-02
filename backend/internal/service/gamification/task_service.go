package gamification

import (
	"fmt"
	"time"
)

// Task defines a reusable challenge for users.
type Task struct {
	ID           uint64  `json:"id"`
	Title        string  `json:"title"`
	Description  string  `json:"description"`
	TaskType     string  `json:"task_type"` // DAILY, WEEKLY, MONTHLY, ONCE
	Metric       string  `json:"metric"`    // carbon, points, orders
	Target       float64 `json:"target"`
	RewardPoints int     `json:"reward_points"`
	IsActive     bool    `json:"is_active"`
}

// TaskProgress tracks a user's progress on a task.
type TaskProgress struct {
	Task        *Task     `json:"task"`
	Current     float64   `json:"current"`
	Completed   bool      `json:"completed"`
	Claimed     bool      `json:"claimed"`
	Percent     float64   `json:"percent"`
	PeriodEnd   string    `json:"period_end"`
	RestartAt   string    `json:"restart_at,omitempty"`
}

// TaskService manages task-based challenges.
type TaskService interface {
	// ListActive returns all active tasks.
	ListActive() ([]Task, error)
	// GetProgress returns a user's progress on a task.
	GetProgress(userID uint64, taskID uint64, periodStart, periodEnd time.Time) (*TaskProgress, error)
	// UpdateProgress updates a user's progress and checks for completion.
	UpdateProgress(userID uint64, taskID uint64, increment float64) (*TaskProgress, error)
	// ClaimReward claims the reward for a completed task.
	ClaimReward(userID uint64, taskID uint64) error
	// GetDailyTasks returns tasks with DAILY type.
	GetDailyTasks() ([]Task, error)
	// GetWeeklyTasks returns tasks with WEEKLY type.
	GetWeeklyTasks() ([]Task, error)
}

type taskService struct {
	tasks []Task
}

// NewTaskService creates a task service with default tasks.
func NewTaskService() TaskService {
	s := &taskService{
		tasks: []Task{
			// Daily tasks
			{ID: 1, Title: "首次回收", Description: "完成第一次塑料回收", TaskType: "DAILY", Metric: "orders", Target: 1, RewardPoints: 50, IsActive: true},
			{ID: 2, Title: "日减碳1kg", Description: "单日减碳达到1公斤", TaskType: "DAILY", Metric: "carbon", Target: 1, RewardPoints: 30, IsActive: true},
			{ID: 3, Title: "连续投放3天", Description: "连续3天进行塑料回收", TaskType: "DAILY", Metric: "streak", Target: 3, RewardPoints: 100, IsActive: true},
			{ID: 4, Title: "回收5kg塑料", Description: "单日回收5公斤塑料", TaskType: "DAILY", Metric: "carbon", Target: 5, RewardPoints: 80, IsActive: true},
			{ID: 5, Title: "分享给好友", Description: "分享你的减碳成果给好友", TaskType: "DAILY", Metric: "share", Target: 1, RewardPoints: 20, IsActive: true},

			// Weekly tasks
			{ID: 10, Title: "周减碳10kg", Description: "本周减碳达到10公斤", TaskType: "WEEKLY", Metric: "carbon", Target: 10, RewardPoints: 200, IsActive: true},
			{ID: 11, Title: "回收3次", Description: "本周完成3次回收", TaskType: "WEEKLY", Metric: "orders", Target: 3, RewardPoints: 150, IsActive: true},
			{ID: 12, Title: "邀请2位好友", Description: "本周邀请2位新朋友加入", TaskType: "WEEKLY", Metric: "invite", Target: 2, RewardPoints: 300, IsActive: true},

			// Monthly tasks
			{ID: 20, Title: "月减碳50kg", Description: "本月减碳达到50公斤", TaskType: "MONTHLY", Metric: "carbon", Target: 50, RewardPoints: 500, IsActive: true},
			{ID: 21, Title: "回收10次", Description: "本月完成10次回收", TaskType: "MONTHLY", Metric: "orders", Target: 10, RewardPoints: 400, IsActive: true},
			{ID: 22, Title: "解锁第一颗星球", Description: "解锁水星", TaskType: "MONTHLY", Metric: "planet", Target: 1, RewardPoints: 1000, IsActive: true},

			// One-time tasks
			{ID: 30, Title: "首次登录", Description: "完成注册并首次登录", TaskType: "ONCE", Metric: "login", Target: 1, RewardPoints: 100, IsActive: true},
			{ID: 31, Title: "完成首次回收", Description: "完成第一次塑料回收", TaskType: "ONCE", Metric: "orders", Target: 1, RewardPoints: 200, IsActive: true},
			{ID: 32, Title: "减碳100kg", Description: "累计减碳达到100公斤", TaskType: "ONCE", Metric: "carbon", Target: 100, RewardPoints: 1000, IsActive: true},
		},
	}
	return s
}

func (s *taskService) ListActive() ([]Task, error) {
	result := make([]Task, 0, len(s.tasks))
	for _, t := range s.tasks {
		if t.IsActive {
			result = append(result, t)
		}
	}
	return result, nil
}

func (s *taskService) GetProgress(userID uint64, taskID uint64, periodStart, periodEnd time.Time) (*TaskProgress, error) {
	// In production, query user_task_progress table.
	// For now, return a placeholder.
	_ = userID
	_ = periodStart
	_ = periodEnd

	for _, t := range s.tasks {
		if t.ID == taskID {
			return &TaskProgress{
				Task:      &t,
				Current:   0,
				Percent:   0,
				PeriodEnd: periodEnd.Format("2006-01-02"),
			}, nil
		}
	}
	return nil, fmt.Errorf("gamification: task not found: %d", taskID)
}

func (s *taskService) UpdateProgress(userID uint64, taskID uint64, increment float64) (*TaskProgress, error) {
	// In production, this would update the database and check completion.
	_ = userID
	_ = increment

	for i := range s.tasks {
		if s.tasks[i].ID == taskID {
			s.tasks[i].IsActive = true // Keep active
			return &TaskProgress{
				Task:      &s.tasks[i],
				Current:   increment,
				Percent:   float64(increment) / s.tasks[i].Target * 100,
				Completed: increment >= s.tasks[i].Target,
				Claimed:   false,
			}, nil
		}
	}
	return nil, fmt.Errorf("gamification: task not found: %d", taskID)
}

func (s *taskService) ClaimReward(userID uint64, taskID uint64) error {
	// In production, credit points and mark task as claimed.
	_ = userID
	_ = taskID
	return nil
}

func (s *taskService) GetDailyTasks() ([]Task, error) {
	result := make([]Task, 0)
	for _, t := range s.tasks {
		if t.TaskType == "DAILY" && t.IsActive {
			result = append(result, t)
		}
	}
	return result, nil
}

func (s *taskService) GetWeeklyTasks() ([]Task, error) {
	result := make([]Task, 0)
	for _, t := range s.tasks {
		if t.TaskType == "WEEKLY" && t.IsActive {
			result = append(result, t)
		}
	}
	return result, nil
}
