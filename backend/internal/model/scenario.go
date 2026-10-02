package model

import "time"

// CarbonScenario represents a carbon reduction scenario type.
type CarbonScenario string

const (
	ScenarioGreenTravel  CarbonScenario = "GREEN_TRAVEL"
	ScenarioRecycling    CarbonScenario = "RECYCLING"
	ScenarioOffice       CarbonScenario = "OFFICE"
	ScenarioHomeEnergy   CarbonScenario = "HOME_ENERGY"
	ScenarioConsumption  CarbonScenario = "CONSUMPTION"
)

// ScenarioActivity defines a specific activity within a scenario.
type ScenarioActivity struct {
	ID           uint64  `gorm:"primaryKey;autoIncrement" json:"id"`
	Scenario     CarbonScenario `gorm:"column:scenario;type:varchar(32);not null;index" json:"scenario"`
	Code         string  `gorm:"column:code;type:varchar(32);not null;uniqueIndex:uk_scenario_activity" json:"code"`
	Name         string  `gorm:"column:name;type:varchar(100);not null" json:"name"`
	NameEn       string  `gorm:"column:name_en;type:varchar(100);default:''" json:"name_en"`
	Description  string  `gorm:"column:description;type:text" json:"description"`
	Metric       string  `gorm:"column:metric;type:varchar(16);not null" json:"metric"` // carbon, orders, distance, etc.
	Unit         string  `gorm:"column:unit;type:varchar(32);not null" json:"unit"`
	FactorValue  float64 `gorm:"column:factor_value;type:decimal(10,4);not null;default:0" json:"factor_value"`
	FactorUnit   string  `gorm:"column:factor_unit;type:varchar(32);default:''" json:"factor_unit"`
	IsActive     bool    `gorm:"column:is_active;type:boolean;default:true" json:"is_active"`
	SortOrder    int     `gorm:"column:sort_order;type:int;not null;default:0" json:"sort_order"`
	CreatedAt    time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt    time.Time `gorm:"column:updated_at;autoCreateTime" json:"updated_at"`
}

// TableName pins the physical table name.
func (ScenarioActivity) TableName() string { return "scenario_activities" }

// UserScenarioProgress tracks a user's progress in a specific scenario.
type UserScenarioProgress struct {
	ID             uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID         uint64    `gorm:"column:user_id;type:bigint unsigned;not null;index" json:"user_id"`
	Scenario       CarbonScenario `gorm:"column:scenario;type:varchar(32);not null;index" json:"scenario"`
	TotalCarbonKg  float64   `gorm:"column:total_carbon_kg;type:decimal(10,2);not null;default:0" json:"total_carbon_kg"`
	TotalActivities int      `gorm:"column:total_activities;type:int;not null;default:0" json:"total_activities"`
	LastActivityAt *time.Time `gorm:"column:last_activity_at" json:"last_activity_at"`
	UpdatedAt      time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName pins the physical table name.
func (UserScenarioProgress) TableName() string { return "user_scenario_progress" }

// ScenarioLeaderboard entry for ranking users by scenario performance.
type ScenarioLeaderboard struct {
	ID         uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	Scenario   CarbonScenario `gorm:"column:scenario;type:varchar(32);not null;index" json:"scenario"`
	UserID     uint64    `gorm:"column:user_id;type:bigint unsigned;not null;index" json:"user_id"`
	Rank       int       `gorm:"column:rank;type:int;not null" json:"rank"`
	CarbonKg   float64   `gorm:"column:carbon_kg;type:decimal(10,2);not null" json:"carbon_kg"`
	PeriodStart time.Time `gorm:"column:period_start;not null" json:"period_start"`
	PeriodEnd   time.Time `gorm:"column:period_end;not null" json:"period_end"`
	UpdatedAt   time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName pins the physical table name.
func (ScenarioLeaderboard) TableName() string { return "scenario_leaderboard" }
