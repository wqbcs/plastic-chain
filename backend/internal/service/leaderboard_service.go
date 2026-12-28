package service

import (
	"fmt"

	"github.com/plastic-chain/backend/internal/repository"
)

// Metric identifiers accepted by the leaderboard and badge services.
const (
	MetricPoints = "points"
	MetricCarbon = "carbon"
)

// LeaderboardEntry is a single ranked row in the leaderboard.
type LeaderboardEntry struct {
	Rank     int     `json:"rank"`
	UserID   uint64  `json:"user_id"`
	Nickname string  `json:"nickname"`
	Avatar   string  `json:"avatar_url"`
	Score    float64 `json:"score"`
	// DataSource 透出「这行是真实用户还是演示造数」：
	// 榜单排除 TEST 后仍保留 DEMO（否则演示库榜单空掉），所以必须能说明白，
	// 否则用户看到「小林爱回收 480 分」会以为是真人，实际是种子数据。
	DataSource string `json:"data_source"`
}

// LeaderboardService ranks users by an aggregated metric.
type LeaderboardService interface {
	// GetTop returns the top `limit` users for the given metric ("points" or
	// "carbon"), highest score first.
	GetTop(metric string, limit int) ([]LeaderboardEntry, error)
	// GetRank returns the 1-based rank and current score for a single user.
	GetRank(userID uint64, metric string) (rank int64, score float64, err error)
}

type leaderboardService struct {
	userRepo   *repository.UserRepository
	pointsRepo *repository.PointsTransactionRepository
	carbonRepo *repository.CarbonRepository
}

// NewLeaderboardService builds a LeaderboardService from the real repositories.
func NewLeaderboardService(userRepo *repository.UserRepository, pointsRepo *repository.PointsTransactionRepository, carbonRepo *repository.CarbonRepository) LeaderboardService {
	return &leaderboardService{userRepo: userRepo, pointsRepo: pointsRepo, carbonRepo: carbonRepo}
}

// GetTop builds the ranked leaderboard, filling nickname/avatar from the user
// repository and falling back to a placeholder when a user record is missing.
func (s *leaderboardService) GetTop(metric string, limit int) ([]LeaderboardEntry, error) {
	if limit <= 0 {
		limit = 50
	}
	var rows []repository.UserAgg
	var err error
	switch metric {
	case MetricCarbon:
		rows, err = s.carbonRepo.TopUsersByCarbon(limit)
	default:
		rows, err = s.pointsRepo.TopUsersByPoints(limit)
	}
	if err != nil {
		return nil, err
	}
	entries := make([]LeaderboardEntry, 0, len(rows))
	for i, row := range rows {
		entry := LeaderboardEntry{Rank: i + 1, UserID: row.UserID, Score: row.Score}
		if u, err := s.userRepo.FindByID(row.UserID); err == nil {
			entry.Nickname = u.Nickname
			entry.Avatar = u.AvatarURL
			entry.DataSource = u.DataSource
		} else {
			// Graceful fallback: never block the board on a missing user row.
			entry.Nickname = fmt.Sprintf("用户#%d", row.UserID)
			entry.Avatar = ""
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// GetRank locates a user's position by counting how many users scored strictly
// higher, then adding one.
func (s *leaderboardService) GetRank(userID uint64, metric string) (int64, float64, error) {
	switch metric {
	case MetricCarbon:
		score, err := s.carbonRepo.CarbonForUser(userID)
		if err != nil {
			return 0, 0, err
		}
		above, err := s.carbonRepo.CountUsersWithCarbonAbove(score)
		if err != nil {
			return 0, 0, err
		}
		return above + 1, score, nil
	default:
		pts, err := s.pointsRepo.UserPoints(userID)
		if err != nil {
			return 0, 0, err
		}
		score := float64(pts)
		above, err := s.pointsRepo.CountUsersWithPointsAbove(int64(pts))
		if err != nil {
			return 0, 0, err
		}
		return above + 1, score, nil
	}
}
