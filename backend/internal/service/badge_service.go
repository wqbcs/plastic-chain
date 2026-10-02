package service

import (
	"github.com/plastic-chain/backend/internal/repository"
)

// Badge is a computed achievement for a user (no dedicated table; derived from
// existing stats). Earned indicates whether the user currently meets the rule.
type Badge struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Earned      bool   `json:"earned"`
}

// BadgeService computes a user's earned badges from their activity stats.
type BadgeService interface {
	// Compute returns the full set of badges with Earned flags for the user.
	Compute(userID uint64) ([]Badge, error)
}

type badgeService struct {
	recyclingRepo *repository.RecyclingOrderRepository
	userRepo      *repository.UserRepository
	leaderboard   LeaderboardService
	invite        InviteService
}

// NewBadgeService builds a BadgeService.
func NewBadgeService(
	recyclingRepo *repository.RecyclingOrderRepository,
	userRepo *repository.UserRepository,
	leaderboard LeaderboardService,
	invite InviteService,
) BadgeService {
	return &badgeService{
		recyclingRepo: recyclingRepo,
		userRepo:      userRepo,
		leaderboard:   leaderboard,
		invite:        invite,
	}
}

// Compute derives badges from recycling history, carbon totals, leaderboard
// rank, and referral counts.
func (s *badgeService) Compute(userID uint64) ([]Badge, error) {
	// 首次回收: at least one recycling order submitted.
	orderCount, err := s.recyclingRepo.CountByUser(userID)
	if err != nil {
		return nil, err
	}
	firstRecycle := orderCount >= 1

	// 百公斤达人: cumulative recycled weight >= 100kg.
	totalKg := 0.0
	if u, ferr := s.userRepo.FindByID(userID); ferr == nil && u != nil {
		totalKg = u.TotalRecycledKg
	}
	heavyRecycler := totalKg >= 100

	// 排行榜前十: points rank <= 10.
	rank, _, err := s.leaderboard.GetRank(userID, MetricPoints)
	if err != nil {
		return nil, err
	}
	topTen := rank > 0 && rank <= 10

	// 邀请达人: invited at least 3 users.
	invited := int64(0)
	if stats, serr := s.invite.GetInviteStats(userID); serr == nil && stats != nil {
		invited = stats.InvitedTotal
	}
	inviter := invited >= 3

	return []Badge{
		{Key: "first_recycle", Name: "首次回收", Description: "完成第一次塑料回收", Earned: firstRecycle},
		{Key: "heavy_recycler", Name: "百公斤达人", Description: "累计回收达到 100kg", Earned: heavyRecycler},
		{Key: "top_ten", Name: "排行榜前十", Description: "积分排行榜进入前 10 名", Earned: topTen},
		{Key: "inviter", Name: "邀请达人", Description: "成功邀请 3 位好友", Earned: inviter},
	}, nil
}
