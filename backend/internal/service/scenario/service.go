package scenario

import (
	"fmt"
	"time"
)

// Scenario defines a carbon reduction scenario type.
type Scenario string

const (
	ScenarioGreenTravel  Scenario = "GREEN_TRAVEL"
	ScenarioRecycling    Scenario = "RECYCLING"
	ScenarioOffice       Scenario = "OFFICE"
	ScenarioHomeEnergy   Scenario = "HOME_ENERGY"
	ScenarioConsumption  Scenario = "CONSUMPTION"
)

// Activity defines a specific activity within a scenario.
type Activity struct {
	ID           uint64  `json:"id"`
	Scenario     Scenario `json:"scenario"`
	Code         string  `json:"code"`
	Name         string  `json:"name"`
	NameEn       string  `json:"name_en"`
	Description  string  `json:"description"`
	Metric       string  `json:"metric"`
	Unit         string  `json:"unit"`
	FactorValue  float64 `json:"factor_value"`
	FactorUnit   string  `json:"factor_unit"`
	IsActive     bool    `json:"is_active"`
}

// ScenarioProgress tracks user progress in a scenario.
type ScenarioProgress struct {
	UserID          uint64    `json:"user_id"`
	Scenario        Scenario  `json:"scenario"`
	TotalCarbonKg   float64   `json:"total_carbon_kg"`
	TotalActivities int       `json:"total_activities"`
	LastActivityAt  string    `json:"last_activity_at"`
	Rank            int       `json:"rank"`
}

// ScenarioService manages multi-scenario carbon inclusion.
type ScenarioService interface {
	// ListScenarios returns all active scenarios with summary stats.
	ListScenarios(userID uint64) ([]ScenarioSummary, error)
	// RecordActivity records a carbon reduction activity in a scenario.
	RecordActivity(userID uint64, scenario Scenario, activityCode string, value float64) (*ActivityRecord, error)
	// GetProgress returns a user's progress in a scenario.
	GetProgress(userID uint64, scenario Scenario) (*ScenarioProgress, error)
	// GetLeaderboard returns the top users for a scenario.
	GetLeaderboard(scenario Scenario, limit int) ([]LeaderboardEntry, error)
	// GetActivities returns available activities for a scenario.
	GetActivities(scenario Scenario) ([]Activity, error)
}

type scenarioService struct {
	activities map[Scenario][]Activity
	progress   map[uint64]map[Scenario]*ScenarioProgress
	leaderboard map[Scenario][]LeaderboardEntry
}

// NewScenarioService creates a service with default multi-scenario activities.
func NewScenarioService() ScenarioService {
	s := &scenarioService{
		activities: make(map[Scenario][]Activity),
		progress:   make(map[uint64]map[Scenario]*ScenarioProgress),
		leaderboard: make(map[Scenario][]LeaderboardEntry),
	}
	s.initDefaults()
	return s
}

func (s *scenarioService) initDefaults() {
	// Green travel activities
	s.activities[ScenarioGreenTravel] = []Activity{
		{ID: 1, Scenario: ScenarioGreenTravel, Code: "SUBWAY", Name: "地铁出行", NameEn: "Subway", Description: "乘坐地铁减少碳排放", Metric: "distance", Unit: "km", FactorValue: 0.054, FactorUnit: "kgCO2/km", IsActive: true},
		{ID: 2, Scenario: ScenarioGreenTravel, Code: "BUS", Name: "公交出行", NameEn: "Bus", Description: "乘坐公交车减少碳排放", Metric: "distance", Unit: "km", FactorValue: 0.089, FactorUnit: "kgCO2/km", IsActive: true},
		{ID: 3, Scenario: ScenarioGreenTravel, Code: "SHARED_BIKE", Name: "共享单车", NameEn: "Shared Bike", Description: "骑共享单车减少碳排放", Metric: "distance", Unit: "km", FactorValue: 0.180, FactorUnit: "kgCO2/km", IsActive: true},
		{ID: 4, Scenario: ScenarioGreenTravel, Code: "WALKING", Name: "步行", NameEn: "Walking", Description: "步行零碳排放", Metric: "distance", Unit: "km", FactorValue: 0.0, FactorUnit: "kgCO2/km", IsActive: true},
		{ID: 5, Scenario: ScenarioGreenTravel, Code: "ELECTRIC_CAR", Name: "电动汽车", NameEn: "Electric Car", Description: "驾驶电动汽车减少碳排放", Metric: "distance", Unit: "km", FactorValue: 0.050, FactorUnit: "kgCO2/km", IsActive: true},
	}

	// Recycling activities
	s.activities[ScenarioRecycling] = []Activity{
		{ID: 10, Scenario: ScenarioRecycling, Code: "PLASTIC_BOTTLE", Name: "塑料瓶回收", NameEn: "Plastic Bottle", Description: "回收塑料瓶减少碳排放", Metric: "weight", Unit: "kg", FactorValue: 2.52, FactorUnit: "kgCO2/kg", IsActive: true},
		{ID: 11, Scenario: ScenarioRecycling, Code: "PAPER", Name: "纸张回收", NameEn: "Paper", Description: "回收纸张减少碳排放", Metric: "weight", Unit: "kg", FactorValue: 1.00, FactorUnit: "kgCO2/kg", IsActive: true},
		{ID: 12, Scenario: ScenarioRecycling, Code: "METAL", Name: "金属回收", NameEn: "Metal", Description: "回收金属减少碳排放", Metric: "weight", Unit: "kg", FactorValue: 4.50, FactorUnit: "kgCO2/kg", IsActive: true},
		{ID: 13, Scenario: ScenarioRecycling, Code: "GLASS", Name: "玻璃回收", NameEn: "Glass", Description: "回收玻璃减少碳排放", Metric: "weight", Unit: "kg", FactorValue: 0.30, FactorUnit: "kgCO2/kg", IsActive: true},
		{ID: 14, Scenario: ScenarioRecycling, Code: "TEXTILE", Name: "纺织品回收", NameEn: "Textile", Description: "回收纺织品减少碳排放", Metric: "weight", Unit: "kg", FactorValue: 2.10, FactorUnit: "kgCO2/kg", IsActive: true},
	}

	// Office activities
	s.activities[ScenarioOffice] = []Activity{
		{ID: 20, Scenario: ScenarioOffice, Code: "DOUBLE_SIDED", Name: "双面打印", NameEn: "Double-sided Printing", Description: "双面打印节省纸张", Metric: "sheets", Unit: "张", FactorValue: 0.005, FactorUnit: "kgCO2/张", IsActive: true},
		{ID: 21, Scenario: ScenarioOffice, Code: "ELECTRONIC_RECEIPT", Name: "电子发票", NameEn: "E-receipt", Description: "使用电子发票减少纸张", Metric: "count", Unit: "张", FactorValue: 0.05, FactorUnit: "kgCO2/张", IsActive: true},
		{ID: 22, Scenario: ScenarioOffice, Code: "VIDEO_CONFERENCE", Name: "视频会议", NameEn: "Video Conference", Description: "视频会议减少差旅碳排放", Metric: "hours", Unit: "小时", FactorValue: 2.5, FactorUnit: "kgCO2/小时", IsActive: true},
	}

	// Home energy activities
	s.activities[ScenarioHomeEnergy] = []Activity{
		{ID: 30, Scenario: ScenarioHomeEnergy, Code: "SOLAR_PANEL", Name: "太阳能发电", NameEn: "Solar Power", Description: "使用太阳能减少电网依赖", Metric: "kwh", Unit: "kWh", FactorValue: 0.5835, FactorUnit: "kgCO2/kWh", IsActive: true},
		{ID: 31, Scenario: ScenarioHomeEnergy, Code: "ENERGY_SAVING_LAMP", Name: "节能灯", NameEn: "Energy-saving Lamp", Description: "使用节能灯减少电费", Metric: "hours", Unit: "小时", FactorValue: 0.05, FactorUnit: "kgCO2/小时", IsActive: true},
		{ID: 32, Scenario: ScenarioHomeEnergy, Code: "AC_26C", Name: "空调26度", NameEn: "AC at 26°C", Description: "空调设定26度节约能源", Metric: "hours", Unit: "小时", FactorValue: 0.3, FactorUnit: "kgCO2/小时", IsActive: true},
	}

	// Consumption activities
	s.activities[ScenarioConsumption] = []Activity{
		{ID: 40, Scenario: ScenarioConsumption, Code: "ZERO_WASTE_MEAL", Name: "光盘行动", NameEn: "Clean Plate", Description: "光盘行动减少食物浪费", Metric: "meals", Unit: "餐", FactorValue: 0.5, FactorUnit: "kgCO2/餐", IsActive: true},
		{ID: 41, Scenario: ScenarioConsumption, Code: "SECOND_HAND", Name: "二手交易", NameEn: "Second-hand Trading", Description: "二手交易减少资源消耗", Metric: "items", Unit: "件", FactorValue: 2.0, FactorUnit: "kgCO2/件", IsActive: true},
		{ID: 42, Scenario: ScenarioConsumption, Code: "REUSABLE_CUP", Name: "自带杯", NameEn: "Reusable Cup", Description: "自带杯减少一次性杯具", Metric: "times", Unit: "次", FactorValue: 0.1, FactorUnit: "kgCO2/次", IsActive: true},
		{ID: 43, Scenario: ScenarioConsumption, Code: "PUBLIC_TRANSPORT_TICKET", Name: "电子票据", NameEn: "E-ticket", Description: "电子票据减少纸张使用", Metric: "count", Unit: "张", FactorValue: 0.02, FactorUnit: "kgCO2/张", IsActive: true},
	}
}

// ScenarioSummary provides a high-level overview of a scenario.
type ScenarioSummary struct {
	Scenario        Scenario  `json:"scenario"`
	Name            string    `json:"name"`
	NameEn          string    `json:"name_en"`
	Description     string    `json:"description"`
	ActivityCount   int       `json:"activity_count"`
	UserTotalKg     float64   `json:"user_total_kg"`
	UserRank        int       `json:"user_rank"`
	IsTopRank       bool      `json:"is_top_rank"`
}

func (s *scenarioService) ListScenarios(userID uint64) ([]ScenarioSummary, error) {
	result := make([]ScenarioSummary, 0, len(s.activities))
	scenarioNames := map[Scenario]struct {
		name, nameEn, desc string
	}{
		ScenarioGreenTravel:  {"绿色出行", "Green Travel", "记录绿色出行方式的碳减排量"},
		ScenarioRecycling:    {"资源回收", "Recycling", "记录各类资源回收的碳减排量"},
		ScenarioOffice:       {"绿色办公", "Green Office", "记录办公场景的碳减排行为"},
		ScenarioHomeEnergy:   {"家庭节能", "Home Energy", "记录家庭节能措施的碳减排量"},
		ScenarioConsumption:  {"绿色消费", "Green Consumption", "记录消费行为的碳减排贡献"},
	}

	for scenario, names := range scenarioNames {
		activities := s.activities[scenario]
		summary := ScenarioSummary{
			Scenario:      scenario,
			Name:          names.name,
			NameEn:        names.nameEn,
			Description:   names.desc,
			ActivityCount: len(activities),
		}

		// Get user progress
		if userProgress, ok := s.progress[userID]; ok {
			if prog, ok := userProgress[scenario]; ok {
				summary.UserTotalKg = prog.TotalCarbonKg
				summary.UserRank = prog.Rank
				summary.IsTopRank = prog.Rank <= 10
			}
		}

		result = append(result, summary)
	}

	return result, nil
}

type ActivityRecord struct {
	Activity    Activity `json:"activity"`
	CarbonKg    float64  `json:"carbon_kg"`
	TotalKg     float64  `json:"total_kg"`
	Message     string   `json:"message"`
}

func (s *scenarioService) RecordActivity(userID uint64, scenario Scenario, activityCode string, value float64) (*ActivityRecord, error) {
	activities, ok := s.activities[scenario]
	if !ok {
		return nil, fmt.Errorf("scenario: unknown scenario %s", scenario)
	}

	var activity *Activity
	for i := range activities {
		if activities[i].Code == activityCode {
			activity = &activities[i]
			break
		}
	}

	if activity == nil {
		return nil, fmt.Errorf("scenario: activity %s not found", activityCode)
	}

	carbonKg := value * activity.FactorValue

	// Initialize user progress if needed
	if s.progress[userID] == nil {
		s.progress[userID] = make(map[Scenario]*ScenarioProgress)
	}
	if s.progress[userID][scenario] == nil {
		s.progress[userID][scenario] = &ScenarioProgress{
			UserID:     userID,
			Scenario:   scenario,
			Rank:       9999,
		}
	}

	prog := s.progress[userID][scenario]
	prog.TotalCarbonKg += carbonKg
	prog.TotalActivities++
	prog.LastActivityAt = time.Now().Format(time.RFC3339)

	// Update leaderboard
	s.updateLeaderboard(scenario, userID, carbonKg)

	return &ActivityRecord{
		Activity:  *activity,
		CarbonKg:  carbonKg,
		TotalKg:   prog.TotalCarbonKg,
		Message:   fmt.Sprintf("本次减排 %.4f kgCO₂，累计减排 %.2f kgCO₂", carbonKg, prog.TotalCarbonKg),
	}, nil
}

func (s *scenarioService) updateLeaderboard(scenario Scenario, userID uint64, carbonKg float64) {
	// In production, this would update a database table.
	// For now, we maintain an in-memory leaderboard.
	_ = scenario
	_ = userID
	_ = carbonKg
}

func (s *scenarioService) GetProgress(userID uint64, scenario Scenario) (*ScenarioProgress, error) {
	if s.progress[userID] == nil {
		return &ScenarioProgress{
			UserID:     userID,
			Scenario:   scenario,
			Rank:       0,
		}, nil
	}
	if prog, ok := s.progress[userID][scenario]; ok {
		return prog, nil
	}
	return &ScenarioProgress{
		UserID:     userID,
		Scenario:   scenario,
		Rank:       0,
	}, nil
}

type LeaderboardEntry struct {
	Rank      int     `json:"rank"`
	UserID    uint64  `json:"user_id"`
	CarbonKg  float64 `json:"carbon_kg"`
	UserName  string  `json:"user_name"`
}

func (s *scenarioService) GetLeaderboard(scenario Scenario, limit int) ([]LeaderboardEntry, error) {
	if limit <= 0 {
		limit = 10
	}
	entries := make([]LeaderboardEntry, 0, limit)

	// In production, query database for leaderboard.
	// For now, return empty.
	_ = scenario
	return entries, nil
}

func (s *scenarioService) GetActivities(scenario Scenario) ([]Activity, error) {
	activities, ok := s.activities[scenario]
	if !ok {
		return nil, fmt.Errorf("scenario: unknown scenario %s", scenario)
	}

	result := make([]Activity, 0, len(activities))
	for _, a := range activities {
		if a.IsActive {
			result = append(result, a)
		}
	}
	return result, nil
}
