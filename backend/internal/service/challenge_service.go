package service

import (
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
)

// ChallengeProgress is a user's standing within a single challenge.
type ChallengeProgress struct {
	Challenge *model.Challenge `json:"challenge"`
	Current   float64          `json:"current"`
	Target    float64          `json:"target"`
	// Percent is current/target*100, clamped to [0, 100].
	Percent   int  `json:"percent"`
	Completed bool `json:"completed"`
}

// ChallengeService manages lightweight recycling challenges and participant
// progress.
type ChallengeService interface {
	// ListActive returns challenges currently in their active window.
	ListActive() ([]model.Challenge, error)
	// GetProgress returns the requesting user's progress on a challenge.
	GetProgress(userID, challengeID uint64) (*ChallengeProgress, error)
}

type challengeService struct {
	challengeRepo *repository.ChallengeRepository
	pointsRepo    *repository.PointsTransactionRepository
	carbonRepo    *repository.CarbonRepository
}

// NewChallengeService builds a ChallengeService backed by real repositories.
func NewChallengeService(challengeRepo *repository.ChallengeRepository, pointsRepo *repository.PointsTransactionRepository, carbonRepo *repository.CarbonRepository) ChallengeService {
	return &challengeService{challengeRepo: challengeRepo, pointsRepo: pointsRepo, carbonRepo: carbonRepo}
}

// ListActive returns challenges whose active window covers now().
func (s *challengeService) ListActive() ([]model.Challenge, error) {
	return s.challengeRepo.ListActive()
}

// GetProgress computes the user's accumulated metric value within the challenge
// window and compares it against the target.
func (s *challengeService) GetProgress(userID, challengeID uint64) (*ChallengeProgress, error) {
	challenge, err := s.challengeRepo.GetByID(challengeID)
	if err != nil {
		return nil, err
	}

	var current float64
	switch challenge.Metric {
	case "carbon":
		current, err = s.carbonRepo.CarbonForUser(userID)
	default: // points
		var pts int
		pts, err = s.pointsRepo.SumForUserInWindow(userID, challenge.StartAt, challenge.EndAt)
		if err == nil {
			current = float64(pts)
		}
	}
	if err != nil {
		return nil, err
	}

	denominator := challenge.Target
	if denominator <= 0 {
		denominator = 1 // avoid divide-by-zero
	}
	percent := int(current / denominator * 100)
	completed := current >= challenge.Target
	if percent > 100 {
		percent = 100
	}
	if percent < 0 {
		percent = 0
	}

	return &ChallengeProgress{
		Challenge: challenge,
		Current:   current,
		Target:    challenge.Target,
		Percent:   percent,
		Completed: completed,
	}, nil
}
