package service

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/plastic-chain/backend/internal/domain/points"
	"github.com/plastic-chain/backend/internal/period"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/internal/service/gamification"
	"github.com/plastic-chain/backend/internal/ws"
	"github.com/plastic-chain/backend/pkg/errcode"
)

// ===== FE-8 游戏化中台（PBML：积分/徽章/里程碑/连续投放） =====
//
// 设计要点（docs/R12-second-wave-ARCHITECTURE.md §0 Q3/Q4）：
//   - 进程内事件总线（Emit → 内存规则 → 写库/广播），零新依赖。
//   - streak 落在 User.StreakDays / StreakLastDate（UTC+8 自然日），O(1) 单表。
//   - 每日首投倍数 / 连续阈值 / 里程碑 / 等级 全部 SysConfig 热配置，缺失回退默认。
//   - 复用 ws.Hub 推 user:{id} 广播 game_event（驱动 OP-3 动画，业务解耦）。

// 事件类型（统一入口 Emit 使用）
const (
	EventRecycle        = "RECYCLE"
	EventDailyBonus     = points.SourceDailyBonus
	EventStreak         = "STREAK"
	EventLevelUp        = "LEVEL_UP"
	EventMilestone      = "MILESTONE"
	EventBadgeUnlock    = "BADGE_UNLOCK"
	EventPointsCredited = "POINTS_CREDITED"
	EventPlanetUnlock   = points.SourcePlanetUnlock
)

// GamificationService is the unified gamification engine (FE-8 + UX-3).
type GamificationService interface {
	// OnRecycleVerified is called by RecyclingService.VerifyOrder AFTER the
	// order is VERIFIED and base points are credited. It computes streak,
	// issues the daily-first bonus, recomputes level/milestones, and pushes
	// the resulting game_event(s) for OP-3 animation.
	OnRecycleVerified(userID, orderID uint64, basePoints int, orderCarbonKg float64, at time.Time) error
	// ListForUser returns the "游戏化中心页" payload: level, continuous days,
	// "today doubled" flag, badges, milestones.
	ListForUser(userID uint64) (*GamificationCenter, error)
	// Emit is the generic event entry point for future event sources (invite,
	// exchange, ...). Currently the recycle path is the only wired producer.
	Emit(eventType string, userID uint64, payload map[string]interface{}) error
}

// GamificationCenter is the FE-8 center-page payload.
type GamificationCenter struct {
	UserID          uint64      `json:"user_id"`
	Level           string      `json:"level"`             // 友好等级名（L1~L5）
	BadgeLevel      string      `json:"badge_level"`       // 原始 BRONZE/SILVER/GOLD/DIAMOND
	LevelProgressKg float64     `json:"level_progress_kg"` // 累计减碳 kg（进度条）
	NextLevelKg     float64     `json:"next_level_kg"`     // 下一等级阈值 kg
	StreakDays      int         `json:"streak_days"`       // 连续投放天数
	TodayDoubled    bool        `json:"today_doubled"`     // 今日是否已是「首投加倍」
	Badges          []Badge     `json:"badges"`
	Milestones      []Milestone `json:"milestones"`
}

// Milestone is one cumulative-carbon achievement checkpoint (FE-8).
type Milestone struct {
	CarbonKg float64 `json:"carbon_kg"`
	Label    string  `json:"label"`
	Reached  bool    `json:"reached"`
}

type gamificationService struct {
	userRepo      *repository.UserRepository
	carbonRepo    *repository.CarbonRepository
	pointsRepo    *repository.PointsTransactionRepository
	badgeSvc      BadgeService
	notiSvc       NotificationService
	hub           *ws.Hub
	sysConfigRepo *repository.SysConfigRepository
	planetSvc     gamification.PlanetService
}

// NewGamificationService builds the gamification engine.
func NewGamificationService(
	userRepo *repository.UserRepository,
	carbonRepo *repository.CarbonRepository,
	pointsRepo *repository.PointsTransactionRepository,
	badgeSvc BadgeService,
	notiSvc NotificationService,
	hub *ws.Hub,
	sysConfigRepo *repository.SysConfigRepository,
	planetSvc gamification.PlanetService,
) GamificationService {
	return &gamificationService{
		userRepo:      userRepo,
		carbonRepo:    carbonRepo,
		pointsRepo:    pointsRepo,
		badgeSvc:      badgeSvc,
		notiSvc:       notiSvc,
		hub:           hub,
		sysConfigRepo: sysConfigRepo,
		planetSvc:     planetSvc,
	}
}

// ===== SysConfig 热配置读取（缺失回退默认，绝不 panic） =====

func (s *gamificationService) readIntConfig(key string, def int) int {
	if s.sysConfigRepo == nil {
		return def
	}
	cfg, err := s.sysConfigRepo.GetByKey(key)
	if err != nil || cfg.ConfigValue == "" {
		return def
	}
	var v int
	if err := json.Unmarshal([]byte(cfg.ConfigValue), &v); err != nil {
		return def
	}
	if v <= 0 {
		return def
	}
	return v
}

func (s *gamificationService) readFloatSliceConfig(key string, def []float64) []float64 {
	if s.sysConfigRepo == nil {
		return def
	}
	cfg, err := s.sysConfigRepo.GetByKey(key)
	if err != nil || cfg.ConfigValue == "" {
		return def
	}
	var v []float64
	if err := json.Unmarshal([]byte(cfg.ConfigValue), &v); err != nil || len(v) == 0 {
		return def
	}
	return v
}

// levelName maps a cumulative-carbon-kg total to a friendly level name.
// Thresholds: <20 → L1, <50 → L2, <100 → L3, <1000 → L4, else L5.
func levelNameOf(kg float64) (name string, nextKg float64) {
	switch {
	case kg < 20:
		return "L1 减塑新星", 20
	case kg < 50:
		return "L2 环保卫士", 50
	case kg < 100:
		return "L3 减碳先锋", 100
	case kg < 1000:
		return "L4 循环达人", 1000
	default:
		return "L5 零碳领袖", -1 // 满级
	}
}

func badgeLevelOf(kg float64) string {
	switch {
	case kg >= 100:
		return "DIAMOND"
	case kg >= 50:
		return "GOLD"
	case kg >= 20:
		return "SILVER"
	default:
		return "BRONZE"
	}
}

// serverDateStr returns the business-calendar day string "2006-01-02".
// 日界与前端的「今天」必须同源，因此复用 period.DateLabel，不再就地拼 +8。
func serverDateStr(t time.Time) string {
	return period.DateLabel(t)
}

// ===== OnRecycleVerified =====

func (s *gamificationService) OnRecycleVerified(userID, orderID uint64, basePoints int, orderCarbonKg float64, at time.Time) error {
	user, err := s.userRepo.FindByID(userID)
	if err != nil {
		return err
	}

	// 读取碳账户（VerifyOrder 已 CreditReduction + UpdateProgress）。
	acct, err := s.carbonRepo.GetOrCreate(userID)
	if err != nil {
		return err
	}
	totalKg := acct.TotalCarbonReductionKg

	// ---- streak + 每日首投加倍 ----
	today := serverDateStr(at)
	multiplier := s.readIntConfig("gamification.daily_bonus_multiplier", 2)
	streakThreshold := s.readIntConfig("gamification.streak_threshold_days", 7)

	isFirstToday := user.StreakLastDate == nil || *user.StreakLastDate != today
	todayDoubled := false
	if isFirstToday {
		// 续算连续天数：昨日则 +1，否则（空/更早→断签）归 1。
		newStreak := 1
		if user.StreakLastDate != nil {
			yesterday := serverDateStr(at.AddDate(0, 0, -1))
			if *user.StreakLastDate == yesterday {
				newStreak = user.StreakDays + 1
			}
		}
		// 跨阈值解锁连续投放徽章（仅当日跨越时发事件）。
		crossedStreak := newStreak >= streakThreshold && user.StreakDays < streakThreshold

		// 补发每日首投加倍差额 = base × (mult-1)。
		if multiplier > 1 && basePoints > 0 {
			bonus := basePoints * (multiplier - 1)
			if err := s.pointsRepo.AddEarn(userID, bonus, points.SourceDailyBonus, fmt.Sprintf("%d", orderID), "每日首投加倍奖励"); err == nil {
				todayDoubled = true
			}
		}

		dateStr := today
		if err := s.userRepo.Update(userID, map[string]interface{}{
			"streak_days":      newStreak,
			"streak_last_date": dateStr,
		}); err != nil {
			return err
		}
		user.StreakDays = newStreak
		user.StreakLastDate = &dateStr

		// 推送每日首投 / 连续徽章事件。
		s.broadcastGameEvent(userID, EventDailyBonus, map[string]interface{}{
			"order_id": orderID, "multiplier": multiplier, "doubled": todayDoubled,
		})
		if crossedStreak {
			s.broadcastGameEvent(userID, EventStreak, map[string]interface{}{
				"streak_days": newStreak, "threshold": streakThreshold,
			})
			if s.notiSvc != nil {
				_ = s.notiSvc.Notify(userID, "streak_unlock", "连续投放徽章解锁",
					fmt.Sprintf("连续投放 %d 天，解锁「连续投放者」徽章", newStreak), "badge", 0)
			}
		}
	}

	// ---- 等级 / 里程碑（与 VerifyOrder 已写入的碳量比较前后态） ----
	prevKg := totalKg - orderCarbonKg
	newLevel, _ := levelNameOf(totalKg)
	prevLevel, _ := levelNameOf(prevKg)
	if newLevel != prevLevel {
		s.broadcastGameEvent(userID, EventLevelUp, map[string]interface{}{
			"level": newLevel, "badge_level": badgeLevelOf(totalKg),
		})
	}

	milestoneThresholds := s.readFloatSliceConfig("gamification.milestone.carbon_kg", []float64{50, 100, 500, 1000})
	for _, m := range milestoneThresholds {
		if totalKg >= m && prevKg < m {
			s.broadcastGameEvent(userID, EventMilestone, map[string]interface{}{
				"carbon_kg": m,
			})
			break // 单次最多一个里程碑事件，避免刷屏
		}
	}

	// ---- 星球解锁奖励：阈值被跨越即发奖（跨越本身幂等） ----
	// PlanetUnlock 页面明确承诺「解锁可得 X 积分」，但此前没有任何发奖逻辑。
	// prevKg < threshold <= totalKg 只会成立一次（累计减碳单调不减），因此不需要
	// 额外的领取表；历史已解锁但未发的用户不回补（避免无证据批量发钱）。
	if s.planetSvc != nil {
		for _, planet := range s.planetSvc.ListDefinitions() {
			if prevKg < planet.UnlockCarbonKg && totalKg >= planet.UnlockCarbonKg {
				if planet.RewardPoints > 0 {
					if err := s.pointsRepo.AddEarn(userID, planet.RewardPoints,
						points.SourcePlanetUnlock, planet.Code,
						"解锁星球「"+planet.Name+"」"); err != nil {
						return fmt.Errorf("gamification: 发放星球奖励 %s 失败: %w", planet.Code, err)
					}
				}
				s.broadcastGameEvent(userID, EventPlanetUnlock, map[string]interface{}{
					"code": planet.Code, "name": planet.Name,
					"reward_points": planet.RewardPoints,
				})
				if s.notiSvc != nil {
					_ = s.notiSvc.Notify(userID, "planet_unlock", "星球解锁",
						fmt.Sprintf("解锁%s，获得 %d 积分", planet.Name, planet.RewardPoints), "planet", 0)
				}
			}
		}
	}

	// 积分到账事件（驱动烟花动画），基础分 + 今日加倍。
	totalAwarded := basePoints
	if todayDoubled {
		totalAwarded = basePoints * multiplier
	}
	s.broadcastGameEvent(userID, EventPointsCredited, map[string]interface{}{
		"amount": totalAwarded, "order_id": orderID,
	})

	return nil
}

// ===== ListForUser（游戏化中心页） =====

func (s *gamificationService) ListForUser(userID uint64) (*GamificationCenter, error) {
	user, err := s.userRepo.FindByID(userID)
	if err != nil {
		return nil, err
	}
	acct, err := s.carbonRepo.GetOrCreate(userID)
	if err != nil {
		return nil, err
	}
	totalKg := acct.TotalCarbonReductionKg

	level, nextKg := levelNameOf(totalKg)

	// 今日是否已首投加倍（用于中心页展示）。
	today := serverDateStr(time.Now())
	todayDoubled := user.StreakLastDate != nil && *user.StreakLastDate == today

	// 徽章：复用 BadgeService 并集成本地连续投放徽章。
	badges := []Badge{}
	if s.badgeSvc != nil {
		if b, berr := s.badgeSvc.Compute(userID); berr == nil {
			badges = b
		}
	}
	streakThreshold := s.readIntConfig("gamification.streak_threshold_days", 7)
	badges = append(badges, Badge{
		Key:         "streak_recycler",
		Name:        "连续投放者",
		Description: fmt.Sprintf("连续投放达到 %d 天", streakThreshold),
		Earned:      user.StreakDays >= streakThreshold,
	})

	// 里程碑。
	milestoneThresholds := s.readFloatSliceConfig("gamification.milestone.carbon_kg", []float64{50, 100, 500, 1000})
	milestones := make([]Milestone, 0, len(milestoneThresholds))
	for i, m := range milestoneThresholds {
		milestones = append(milestones, Milestone{
			CarbonKg: m,
			Label:    fmt.Sprintf("累计减碳 %.0f kg", m),
			Reached:  totalKg >= m,
		})
		_ = i
	}

	return &GamificationCenter{
		UserID:          userID,
		Level:           level,
		BadgeLevel:      badgeLevelOf(totalKg),
		LevelProgressKg: totalKg,
		NextLevelKg:     nextKg,
		StreakDays:      user.StreakDays,
		TodayDoubled:    todayDoubled,
		Badges:          badges,
		Milestones:      milestones,
	}, nil
}

// ===== Emit（通用事件入口） =====

func (s *gamificationService) Emit(eventType string, userID uint64, payload map[string]interface{}) error {
	s.broadcastGameEvent(userID, eventType, payload)
	return nil
}

// broadcastGameEvent pushes a game_event to the user's realtime room (OP-3 解耦).
func (s *gamificationService) broadcastGameEvent(userID uint64, sub string, data map[string]interface{}) {
	payload, err := json.Marshal(map[string]interface{}{
		"type": "game_event",
		"sub":  sub,
		"ts":   time.Now().UnixMilli(),
		"data": data,
	})
	if err != nil || s.hub == nil {
		return
	}
	s.hub.PublishToUser(userID, payload)
}

// ensure errcode import is used (defensive; avoids unused-import churn if the
// sentinel set is extended later in this file).
var _ = errcode.ErrNotFound
