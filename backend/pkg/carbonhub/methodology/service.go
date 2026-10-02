package methodology

import (
	"fmt"
	"time"
)

// Standard defines a carbon inclusion methodology standard.
type Standard struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Code          string    `json:"code"`           // e.g. "DB11/T 3043"
	Version       string    `json:"version"`
	Region        string    `json:"region"`         // e.g. "Beijing", "Shenzhen"
	Country       string    `json:"country"`        // e.g. "CN"
	ActivityTypes []string  `json:"activity_types"` // Supported activity types
	BaseFormula   string    `json:"base_formula"`   // Mathematical formula
	Description   string    `json:"description"`
	SourceURL     string    `json:"source_url"`
	EffectiveFrom time.Time `json:"effective_from"`
	EffectiveTo   *time.Time `json:"effective_to"`
	IsActive      bool      `json:"is_active"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// ActivityType defines a specific carbon reduction activity.
type ActivityType struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	NameEn       string  `json:"name_en"`
	Category     string  `json:"category"` // green_travel, recycling, energy_saving, etc.
	StandardID   string  `json:"standard_id"`
	Unit         string  `json:"unit"` // e.g. "km", "kg", "kWh"
	FactorValue  float64 `json:"factor_value"`
	FactorUnit   string  `json:"factor_unit"`
	Formula      string  `json:"formula"`
	Description  string  `json:"description"`
	IsActive     bool    `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// MethodologyService manages carbon inclusion methodology standards and
// activity emission factors.
type MethodologyService interface {
	// ListStandards returns all active methodology standards.
	ListStandards() ([]Standard, error)

	// GetStandard returns a specific standard by ID.
	GetStandard(id string) (*Standard, error)

	// ListActivities returns activities for a standard.
	ListActivities(standardID string) ([]ActivityType, error)

	// GetActivity returns a specific activity by ID.
	GetActivity(id string) (*ActivityType, error)

	// CalculateReduction calculates carbon reduction for an activity.
	// Returns the reduction in kgCO2e.
	CalculateReduction(activityID string, value float64) (float64, error)

	// GetDefaultFactor returns the default emission factor for an activity type.
	GetDefaultFactor(activityType string, region string) (float64, error)
}

// standardService implements MethodologyService.
type standardService struct {
	standards map[string]*Standard
	activities map[string]map[string]*ActivityType // standardID -> activityID -> ActivityType
}

// NewMethodologyService creates a service with built-in standards from DB11/T 3043
// and Shenzhen methodology.
func NewMethodologyService() MethodologyService {
	s := &standardService{
		standards:  make(map[string]*Standard),
		activities: make(map[string]map[string]*ActivityType),
	}
	s.initDefaults()
	return s
}

func (s *standardService) initDefaults() {
	// Beijing standard DB11/T 3043
	beijing := &Standard{
		ID:            "beijing-db11t3043",
		Name:          "北京市碳普惠方法学",
		Code:          "DB11/T 3043",
		Version:       "2024",
		Region:        "Beijing",
		Country:       "CN",
		ActivityTypes: []string{"green_travel", "recycling", "energy_saving"},
		BaseFormula:   "E = A × EF",
		Description:   "北京市碳排放普惠方法学，规范绿色出行、资源回收等活动的碳减排量核算",
		SourceURL:     "http://www.beijing.gov.cn",
		IsActive:      true,
	}
	s.standards[beijing.ID] = beijing

	// Shenzhen standard
	shenzhen := &Standard{
		ID:            "shenzhen-methodology",
		Name:          "深圳市低碳公共出行碳普惠方法学",
		Code:          "SZ-2024-01",
		Version:       "2024.1",
		Region:        "Shenzhen",
		Country:       "CN",
		ActivityTypes: []string{"green_travel", "public_transport"},
		BaseFormula:   "E = Σ(Ai × EFi)",
		Description:   "深圳市低碳公共出行碳普惠方法学，覆盖地铁、公交、共享单车等出行方式",
		SourceURL:     "http://www.sz.gov.cn",
		IsActive:      true,
	}
	s.standards[shenzhen.ID] = shenzhen

	// Green travel activities
	activities := map[string]*ActivityType{
		"subway": {
			ID:           "activity-subway",
			Name:         "地铁出行",
			NameEn:       "Subway",
			Category:     "green_travel",
			StandardID:   "shenzhen-methodology",
			Unit:         "km",
			FactorValue:  0.054,
			FactorUnit:   "kgCO2/km",
			Formula:      "减排量 = 行驶距离 × 0.054",
			Description:  "地铁出行相比私家车的碳减排量",
			IsActive:     true,
		},
		"bus": {
			ID:           "activity-bus",
			Name:         "公交出行",
			NameEn:       "Bus",
			Category:     "green_travel",
			StandardID:   "shenzhen-methodology",
			Unit:         "km",
			FactorValue:  0.089,
			FactorUnit:   "kgCO2/km",
			Formula:      "减排量 = 行驶距离 × 0.089",
			Description:  "公交出行相比私家车的碳减排量",
			IsActive:     true,
		},
		"shared_bike": {
			ID:           "activity-shared-bike",
			Name:         "共享单车",
			NameEn:       "Shared Bike",
			Category:     "green_travel",
			StandardID:   "shenzhen-methodology",
			Unit:         "km",
			FactorValue:  0.180,
			FactorUnit:   "kgCO2/km",
			Formula:      "减排量 = 行驶距离 × 0.180",
			Description:  "共享单车出行相比私家车的碳减排量",
			IsActive:     true,
		},
		"walking": {
			ID:           "activity-walking",
			Name:         "步行",
			NameEn:       "Walking",
			Category:     "green_travel",
			StandardID:   "shenzhen-methodology",
			Unit:         "km",
			FactorValue:  0.000,
			FactorUnit:   "kgCO2/km",
			Formula:      "减排量 = 行驶距离 × 0.000",
			Description:  "步行零碳排放",
			IsActive:     true,
		},
		"recycling_plastic": {
			ID:           "activity-recycling-plastic",
			Name:         "塑料回收",
			NameEn:       "Plastic Recycling",
			Category:     "recycling",
			StandardID:   "beijing-db11t3043",
			Unit:         "kg",
			FactorValue:  2.52,
			FactorUnit:   "kgCO2/kg",
			Formula:      "减排量 = 回收重量 × 2.52",
			Description:  "塑料回收相比原生塑料生产的碳减排量（天工数据）",
			IsActive:     true,
		},
	}
	s.activities[shenzhen.ID] = make(map[string]*ActivityType)
	s.activities[beijing.ID] = make(map[string]*ActivityType)
	for _, act := range activities {
		s.activities[act.StandardID][act.ID] = act
	}
}

func (s *standardService) ListStandards() ([]Standard, error) {
	result := make([]Standard, 0, len(s.standards))
	for _, st := range s.standards {
		if st.IsActive {
			result = append(result, *st)
		}
	}
	return result, nil
}

func (s *standardService) GetStandard(id string) (*Standard, error) {
	st, ok := s.standards[id]
	if !ok {
		return nil, ErrNotFound
	}
	return st, nil
}

func (s *standardService) ListActivities(standardID string) ([]ActivityType, error) {
	acts, ok := s.activities[standardID]
	if !ok {
		return nil, ErrNotFound
	}
	result := make([]ActivityType, 0, len(acts))
	for _, act := range acts {
		if act.IsActive {
			result = append(result, *act)
		}
	}
	return result, nil
}

func (s *standardService) GetActivity(id string) (*ActivityType, error) {
	for _, acts := range s.activities {
		if act, ok := acts[id]; ok {
			return act, nil
		}
	}
	return nil, ErrNotFound
}

func (s *standardService) CalculateReduction(activityID string, value float64) (float64, error) {
	act, err := s.GetActivity(activityID)
	if err != nil {
		return 0, err
	}
	return value * act.FactorValue, nil
}

func (s *standardService) GetDefaultFactor(activityType, region string) (float64, error) {
	for _, acts := range s.activities {
		for _, act := range acts {
			if act.Category == activityType && act.IsActive {
				return act.FactorValue, nil
			}
		}
	}
	return 0, ErrNotFound
}

// Errors
var ErrNotFound = fmt.Errorf("methodology: not found")
