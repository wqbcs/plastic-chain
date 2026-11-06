package model

import "time"

// Planet represents a unlockable planet in the "Planet Unlock" game mode.
// Each planet requires a cumulative carbon reduction threshold.
type Planet struct {
	ID             uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	Code           string    `gorm:"column:code;type:varchar(32);not null;uniqueIndex" json:"code"` // e.g. "MARS", "EARTH"
	Name           string    `gorm:"column:name;type:varchar(100);not null" json:"name"`            // e.g. "火星", "地球"
	Description    string    `gorm:"column:description;type:text" json:"description"`               // Planet lore
	ImageURL       string    `gorm:"column:image_url;type:varchar(255);default:''" json:"image_url"`
	UnlockCarbonKg float64   `gorm:"column:unlock_carbon_kg;type:decimal(10,2);not null" json:"unlock_carbon_kg"` // Threshold
	RewardPoints   int       `gorm:"column:reward_points;type:int;not null;default:0" json:"reward_points"`
	Order          int       `gorm:"column:order_num;type:int;not null;default:0" json:"order"` // Display order
	IsActive       bool      `gorm:"column:is_active;type:boolean;default:true" json:"is_active"`
	CreatedAt      time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt      time.Time `gorm:"column:updated_at;autoCreateTime" json:"updated_at"`
}

// TableName pins the physical table name.
func (Planet) TableName() string { return "planets" }

// UserPlanet is the junction table between users and planets they've unlocked.
type UserPlanet struct {
	ID         uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID     uint64    `gorm:"column:user_id;type:bigint unsigned;not null;index;uniqueIndex:uk_user_planet" json:"user_id"`
	PlanetID   uint64    `gorm:"column:planet_id;type:bigint unsigned;not null;index" json:"planet_id"`
	UnlockedAt time.Time `gorm:"column:unlocked_at;not null" json:"unlocked_at"`
}

// TableName pins the physical table name.
func (UserPlanet) TableName() string { return "user_planets" }

// TaskType defines the frequency of a task.
type TaskType string

const (
	TaskDaily   TaskType = "DAILY"
	TaskWeekly  TaskType = "WEEKLY"
	TaskMonthly TaskType = "MONTHLY"
	TaskOnce    TaskType = "ONCE"
)

// Task defines a challenge that users can complete for rewards.
type Task struct {
	ID           uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	Title        string    `gorm:"column:title;type:varchar(128);not null" json:"title"`
	Description  string    `gorm:"column:description;type:varchar(512)" json:"description"`
	TaskType     TaskType  `gorm:"column:task_type;type:varchar(16);not null" json:"task_type"`
	Metric       string    `gorm:"column:metric;type:varchar(16);not null" json:"metric"` // carbon, points, orders
	Target       float64   `gorm:"column:target;type:decimal(12,2);not null" json:"target"`
	RewardPoints int       `gorm:"column:reward_points;type:int;not null;default:0" json:"reward_points"`
	IsActive     bool      `gorm:"column:is_active;type:boolean;default:true" json:"is_active"`
	SortOrder    int       `gorm:"column:sort_order;type:int;not null;default:0" json:"sort_order"`
	CreatedAt    time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt    time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName pins the physical table name.
func (Task) TableName() string { return "tasks" }

// UserTaskProgress tracks a user's progress on a specific task.
type UserTaskProgress struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID    uint64    `gorm:"column:user_id;type:bigint unsigned;not null;index" json:"user_id"`
	TaskID    uint64    `gorm:"column:task_id;type:bigint unsigned;not null;index" json:"task_id"`
	Current   float64   `gorm:"column:current;type:decimal(12,2);not null;default:0" json:"current"`
	Completed bool      `gorm:"column:completed;type:boolean;default:false" json:"completed"`
	Claimed   bool      `gorm:"column:claimed;type:boolean;default:false" json:"claimed"`
	PeriodEnd time.Time `gorm:"column:period_end;not null" json:"period_end"` // When the task period resets
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName pins the physical table name.
func (UserTaskProgress) TableName() string { return "user_task_progress" }

// TaskClaim 是「某用户在某周期内领取过某任务奖励」的唯一事实记录。
//
// 为什么不持久化进度：进度是对核销事件的派生视图（订单数、减碳量、邀请数），
// 另存一张进度表必然与权威事件漂移——修了订单却忘了加进度，用户就会看到
// 「已完成但进度 0」。唯一必须落库的是「领取」这一不可重放的副作用，因为它
// 直接对应一笔积分流水。唯一索引保证并发重复领取只成功一次。
type TaskClaim struct {
	ID           uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID       uint64    `gorm:"column:user_id;type:bigint unsigned;not null;index;uniqueIndex:uk_task_claim" json:"user_id"`
	TaskID       uint64    `gorm:"column:task_id;type:bigint unsigned;not null;uniqueIndex:uk_task_claim" json:"task_id"`
	PeriodKey    string    `gorm:"column:period_key;type:varchar(32);not null;uniqueIndex:uk_task_claim" json:"period_key"`
	RewardPoints int       `gorm:"column:reward_points;type:int;not null;default:0" json:"reward_points"`
	ClaimedAt    time.Time `gorm:"column:claimed_at;autoCreateTime" json:"claimed_at"`
}

// TableName pins the physical table name.
func (TaskClaim) TableName() string { return "task_claims" }

// TaskShare 是用户「完成一次分享」的事实记录。
//
// 分享动作发生在客户端，只能由客户端上报；但服务端必须按自然日去重，否则
// 同一次分享可以被反复上报，把「分享 1 次」变成无限刷分入口。因此唯一索引
// 落在 (user_id, period_key)，重复上报只保留第一条事实，进度按事实计数。
// Channel 仅用于审计与后续渠道分析，不参与进度口径。
type TaskShare struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID    uint64    `gorm:"column:user_id;type:bigint unsigned;not null;index;uniqueIndex:uk_task_share_period" json:"user_id"`
	PeriodKey string    `gorm:"column:period_key;type:varchar(32);not null;uniqueIndex:uk_task_share_period" json:"period_key"`
	Channel   string    `gorm:"column:channel;type:varchar(16);not null" json:"channel"`
	SharedAt  time.Time `gorm:"column:shared_at;autoCreateTime" json:"shared_at"`
}

// TableName pins the physical table name.
func (TaskShare) TableName() string { return "task_shares" }
