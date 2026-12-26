package service

import (
	"errors"
	"fmt"
	"time"

	"github.com/plastic-chain/backend/internal/domain/points"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/errcode"

	"gorm.io/gorm"
)

// DefaultInviteRewardPoints is credited to the inviter when the invitee
// completes their first recycling order.
const DefaultInviteRewardPoints = 50

// InviteStats summarises a user's referral activity.
type InviteStats struct {
	InvitedTotal  int64 `json:"invited_total"`
	RewardedCount int   `json:"rewarded_count"`
	EarnedPoints  int   `json:"earned_points"`
}

// InviteService owns referral / invite logic.
type InviteService interface {
	// BindInvite links invitee to the inviter identified by code. It is
	// idempotent (a second call is a no-op) and rejects self-invites and
	// unknown codes.
	BindInvite(inviteeID uint64, code string) error
	// RewardInviterIfFirstOrder rewards the invitee's inviter on the invitee's
	// first recycling order. It is a no-op when there is no relation or the
	// relation was already rewarded.
	RewardInviterIfFirstOrder(userID uint64) error
	// GetInviteStats returns the caller's referral summary.
	GetInviteStats(userID uint64) (*InviteStats, error)
	// ListInvitees returns the caller's recent invitees (masked projection).
	// It is a separate call so hot paths (badge computation) do not pay for it.
	ListInvitees(userID uint64, limit int) ([]repository.InviteeSummary, error)
}

type inviteService struct {
	inviteRepo *repository.InviteRelationRepository
	userRepo   *repository.UserRepository
	pointsRepo *repository.PointsTransactionRepository
}

// NewInviteService builds an InviteService backed by the real repositories.
func NewInviteService(inviteRepo *repository.InviteRelationRepository, userRepo *repository.UserRepository, pointsRepo *repository.PointsTransactionRepository) InviteService {
	return &inviteService{inviteRepo: inviteRepo, userRepo: userRepo, pointsRepo: pointsRepo}
}

// BindInvite records a PENDING referral relation.
func (s *inviteService) BindInvite(inviteeID uint64, code string) error {
	if code == "" {
		return fmt.Errorf("invite code is required")
	}

	// Resolve the inviter by code.
	inviter, err := s.userRepo.FindByInviteCode(code)
	if err != nil {
		if errors.Is(err, errcode.ErrNotFound) {
			return fmt.Errorf("invalid invite code")
		}
		return err
	}

	// Cannot invite oneself.
	if inviter.ID == inviteeID {
		return fmt.Errorf("cannot invite yourself")
	}

	// Idempotent: if a relation already exists, do nothing.
	if _, ferr := s.inviteRepo.FindByInvitee(inviteeID); ferr == nil {
		return nil
	} else if !errors.Is(ferr, errcode.ErrNotFound) {
		return ferr
	}

	rel := &model.InviteRelation{
		InviterID:  inviter.ID,
		InviteeID:  inviteeID,
		Status:     "PENDING",
		InviteCode: code,
	}
	return s.inviteRepo.Create(rel)
}

// RewardInviterIfFirstOrder credits the inviter exactly once, on the invitee's
// first recycling order. The relation flip, balance increment and ledger row
// land in one transaction so a partial failure cannot leave a credited but
// unlogged (or flipped but uncredited) referral reward.
func (s *inviteService) RewardInviterIfFirstOrder(userID uint64) error {
	rel, err := s.inviteRepo.FindByInvitee(userID)
	if err != nil {
		if errors.Is(err, errcode.ErrNotFound) {
			// No referral relationship -> nothing to reward.
			return nil
		}
		return err
	}
	if rel.Status == "REWARDED" {
		return nil
	}

	var balanceAfter int
	err = s.inviteRepo.Transaction(func(tx *gorm.DB) error {
		// Conditional flip: only a PENDING relation can move to REWARDED.
		// Rows == 0 means a racing request already won the reward; treat it as a
		// no-op and do not credit the inviter a second time.
		rows, ferr := s.inviteRepo.MarkRewardedTx(tx, userID, DefaultInviteRewardPoints)
		if ferr != nil {
			return ferr
		}
		if rows == 0 {
			return nil
		}

		// Atomic balance increment (expression, not a stale read-then-write);
		// re-read the post-credit balance inside the tx for the ledger row.
		creditRows, ferr := s.userRepo.CreditPoints(tx, rel.InviterID, DefaultInviteRewardPoints)
		if ferr != nil {
			return ferr
		}
		if creditRows == 0 {
			return errcode.ErrNotFound
		}
		balanceAfter, ferr = s.userRepo.BalanceTx(tx, rel.InviterID)
		if ferr != nil {
			return ferr
		}

		return s.pointsRepo.CreateTx(tx, &model.PointsTransaction{
			UserID:       rel.InviterID,
			Amount:       DefaultInviteRewardPoints,
			BalanceAfter: balanceAfter,
			Type:         "EARN",
			SourceType:   points.SourceInviteReward,
			SourceID:     fmt.Sprintf("invite_%d", userID),
			Description:  "邀请好友奖励积分",
			Status:       "CREDITED",
			CreatedAt:    time.Now(),
		})
	})
	return err
}

// ListInvitees returns the caller's recent invitees. Empty is returned as a
// nil slice; the handler serialises it as null and the client treats it as [].
func (s *inviteService) ListInvitees(userID uint64, limit int) ([]repository.InviteeSummary, error) {
	return s.inviteRepo.ListByInviter(userID, limit)
}

// GetInviteStats aggregates the caller's referral totals.
func (s *inviteService) GetInviteStats(userID uint64) (*InviteStats, error) {
	total, rewarded, err := s.inviteRepo.CountByInviter(userID)
	if err != nil {
		return nil, err
	}
	earned, err := s.inviteRepo.SumRewardPoints(userID)
	if err != nil {
		return nil, err
	}
	return &InviteStats{
		InvitedTotal:  total,
		RewardedCount: int(rewarded),
		EarnedPoints:  earned,
	}, nil
}
