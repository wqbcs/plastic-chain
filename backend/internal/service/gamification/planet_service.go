package gamification

import (
	"fmt"
)

// Planet represents an unlockable planet in the game mode.
type Planet struct {
	ID             uint64  `json:"id"`
	Code           string  `json:"code"`
	Name           string  `json:"name"`
	Description    string  `json:"description"`
	ImageURL       string  `json:"image_url"`
	UnlockCarbonKg float64 `json:"unlock_carbon_kg"`
	RewardPoints   int     `json:"reward_points"`
	Order          int     `json:"order"`
	IsUnlocked     bool    `json:"is_unlocked"`
	UnlockedAt     string  `json:"unlocked_at,omitempty"`
}

// PlanetState is the current user's planet progress.
//
// TotalCarbonKg 必须和 Planets 里的 IsUnlocked 出自同一个入参：
// 前端曾自己找「当前累计减碳」的替代来源（游戏化中心的 level_progress_kg），
// 那一步拿不到值就退成 0，于是进度条左端写 0.0 kg、右端写 10 kg、
// 提示又说「再回收 2.3 kg」——同屏三个数字互相对不上。
// 信封里带上这个值，页面就没有第二个数据源可选。
type PlanetState struct {
	UserID        uint64   `json:"user_id"`
	Planets       []Planet `json:"planets"`
	CurrentPlanet string   `json:"current_planet"`
	NextPlanetKg  float64  `json:"next_planet_kg"`
	TotalUnlocked int      `json:"total_unlocked"`
	TotalCarbonKg float64  `json:"total_carbon_kg"`
}

// PlanetService manages planet unlock game mode.
type PlanetService interface {
	// ListPlanets returns all planets with their unlock status for a user.
	ListPlanets(userID uint64, totalCarbonKg float64) (*PlanetState, error)
	// GetNextPlanet returns the next planet to unlock.
	GetNextPlanet(totalCarbonKg float64) (*Planet, error)
	// CalculateProgress returns the progress toward the next planet.
	CalculateProgress(totalCarbonKg, nextPlanetKg float64) float64
	// ListDefinitions returns the static planet definitions (thresholds and
	// reward points). Used by the recycle path to award points exactly when a
	// threshold is crossed — the crossing itself is the idempotency key.
	ListDefinitions() []Planet
}

type planetService struct {
	planets []Planet
}

// NewPlanetService creates a planet service with default planets.
func NewPlanetService() PlanetService {
	p := &planetService{
		planets: []Planet{
			{ID: 1, Code: "MERCURY", Name: "水星", Description: "距离太阳最近的行星，表面温度高达430°C", ImageURL: "/assets/planets/mercury.svg", UnlockCarbonKg: 10, RewardPoints: 100, Order: 1},
			{ID: 2, Code: "VENUS", Name: "金星", Description: "太阳系最热的行星，被称为地球的\"姊妹星\"", ImageURL: "/assets/planets/venus.svg", UnlockCarbonKg: 30, RewardPoints: 300, Order: 2},
			{ID: 3, Code: "EARTH", Name: "地球", Description: "我们的家园，蓝色的星球，生命的摇篮", ImageURL: "/assets/planets/earth.svg", UnlockCarbonKg: 50, RewardPoints: 500, Order: 3},
			{ID: 4, Code: "MARS", Name: "火星", Description: "红色星球，人类探索的下一个目标", ImageURL: "/assets/planets/mars.svg", UnlockCarbonKg: 100, RewardPoints: 1000, Order: 4},
			{ID: 5, Code: "JUPITER", Name: "木星", Description: "太阳系最大的行星，气态巨行星", ImageURL: "/assets/planets/jupiter.svg", UnlockCarbonKg: 200, RewardPoints: 2000, Order: 5},
			{ID: 6, Code: "SATURN", Name: "土星", Description: "美丽的光环行星，密度小于水", ImageURL: "/assets/planets/saturn.svg", UnlockCarbonKg: 500, RewardPoints: 5000, Order: 6},
			{ID: 7, Code: "URANUS", Name: "天王星", Description: "冰巨星，自转轴几乎平躺在轨道面上", ImageURL: "/assets/planets/uranus.svg", UnlockCarbonKg: 1000, RewardPoints: 10000, Order: 7},
			{ID: 8, Code: "NEPTUNE", Name: "海王星", Description: "太阳系最远的行星，风速最快的星球", ImageURL: "/assets/planets/neptune.svg", UnlockCarbonKg: 2000, RewardPoints: 20000, Order: 8},
		},
	}
	return p
}

func (s *planetService) ListPlanets(userID uint64, totalCarbonKg float64) (*PlanetState, error) {
	state := &PlanetState{
		UserID:        userID,
		Planets:       make([]Planet, len(s.planets)),
		TotalUnlocked: 0,
		TotalCarbonKg: totalCarbonKg,
	}

	for i, p := range s.planets {
		unlocked := totalCarbonKg >= p.UnlockCarbonKg
		planet := p
		planet.IsUnlocked = unlocked
		if unlocked {
			state.TotalUnlocked++
		}
		state.Planets[i] = planet
	}

	// Find next planet
	for _, p := range s.planets {
		if totalCarbonKg < p.UnlockCarbonKg {
			state.NextPlanetKg = p.UnlockCarbonKg
			state.CurrentPlanet = p.Code
			break
		}
	}

	return state, nil
}

func (s *planetService) ListDefinitions() []Planet {
	out := make([]Planet, len(s.planets))
	copy(out, s.planets)
	return out
}

func (s *planetService) GetNextPlanet(totalCarbonKg float64) (*Planet, error) {
	for _, p := range s.planets {
		if totalCarbonKg < p.UnlockCarbonKg {
			return &p, nil
		}
	}
	return nil, fmt.Errorf("gamification: all planets unlocked")
}

func (s *planetService) CalculateProgress(totalCarbonKg, nextPlanetKg float64) float64 {
	if nextPlanetKg <= 0 {
		return 100
	}
	progress := (totalCarbonKg / nextPlanetKg) * 100
	if progress > 100 {
		progress = 100
	}
	return progress
}
