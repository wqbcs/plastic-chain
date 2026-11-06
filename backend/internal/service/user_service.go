package service

import (
	"errors"
	"fmt"
	"time"

	"github.com/plastic-chain/backend/internal/domain/points"
	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/errcode"
	"gorm.io/gorm"
)

// UserService owns C-end user profile and points-bookkeeping logic.
type UserService struct {
	userRepo      *repository.UserRepository
	carbonRepo    *repository.CarbonRepository
	pointsRepo    *repository.PointsTransactionRepository
	inviteService InviteService
}

// NewUserService builds a UserService backed by the real repositories.
func NewUserService(userRepo *repository.UserRepository, carbonRepo *repository.CarbonRepository, pointsRepo *repository.PointsTransactionRepository, inviteService InviteService) *UserService {
	return &UserService{userRepo: userRepo, carbonRepo: carbonRepo, pointsRepo: pointsRepo, inviteService: inviteService}
}

// Register creates a brand-new C-end user (openid + nickname + avatar), assigns
// a registration bonus of 100 points, and creates the associated carbon
// account. A duplicate openid returns an error.
func (s *UserService) Register(openid, nickname, avatar string) (*model.User, error) {
	if _, err := s.userRepo.FindByOpenID(openid); err == nil {
		return nil, fmt.Errorf("user already registered")
	} else if !errors.Is(err, errcode.ErrNotFound) {
		return nil, err
	}

	user := &model.User{
		OpenID:    openid,
		Nickname:  nickname,
		AvatarURL: avatar,
		Status:    "ACTIVE",
	}
	if err := s.userRepo.Create(user); err != nil {
		return nil, err
	}

	// Ensure the carbon account exists for the new user.
	if _, err := s.carbonRepo.GetOrCreate(user.ID); err != nil {
		return nil, err
	}

	// Record the registration bonus transaction.
	bonus := &model.PointsTransaction{
		UserID:       user.ID,
		Amount:       100,
		BalanceAfter: 100,
		Type:         "EARN",
		SourceType:   points.SourceRegistrationBonus,
		SourceID:     "reg_" + openid,
		Description:  "新用户注册奖励积分",
		Status:       "CREDITED",
		CreatedAt:    time.Now(),
	}
	if err := s.pointsRepo.Create(bonus); err != nil {
		return nil, err
	}
	return user, nil
}

// GetMe returns the user profile by id.
func (s *UserService) GetMe(userID uint64) (*model.User, error) {
	return s.userRepo.FindByID(userID)
}

// GetCarbonAccount returns or creates the user's carbon account.
func (s *UserService) GetCarbonAccount(userID uint64) (*model.CarbonAccount, error) {
	return s.carbonRepo.GetOrCreate(userID)
}

// ListUsers returns users for the admin view with server-side search/sort/page.
// The admin list searches nickname/phone and supports the status filter, so it
// delegates to ListAdminFilter (not the plain List) which owns that logic.
func (s *UserService) ListUsers(q dto.ListQuery) ([]model.User, int64, error) {
	return s.userRepo.ListAdminFilter(q)
}

// UpdateMe applies a partial profile update (nickname / avatar_url only).
func (s *UserService) UpdateMe(userID uint64, changes map[string]string) error {
	allowed := map[string]interface{}{}
	if v, ok := changes["nickname"]; ok {
		allowed["nickname"] = v
	}
	if v, ok := changes["avatar_url"]; ok {
		allowed["avatar_url"] = v
	}
	if len(allowed) == 0 {
		return nil
	}
	return s.userRepo.Update(userID, allowed)
}

// MarkOnboarded records that the user has finished the UX-1 3-step new-user
// onboarding guide (PRD P0-2 ②). Idempotent: re-marking is a no-op at the
// repository level.
func (s *UserService) MarkOnboarded(userID uint64) error {
	return s.userRepo.Update(userID, map[string]interface{}{"onboarded": true})
}

// AdjustPoints credits or debits a user's balance by an admin action and writes
// an ADJUST transaction recording the new balance.
func (s *UserService) AdjustPoints(userID uint64, amount int, description string) error {
	// Use gorm.Expr for atomic balance update to avoid lost updates (B3 fix).
	if err := s.userRepo.Update(userID, map[string]interface{}{
		"points_balance": gorm.Expr("points_balance + ?", amount),
	}); err != nil {
		return err
	}

	// Re-read to get the new balance for the transaction record.
	user, err := s.userRepo.FindByID(userID)
	if err != nil {
		return err
	}

	tx := &model.PointsTransaction{
		UserID:       userID,
		Amount:       amount,
		BalanceAfter: user.PointsBalance,
		Type:         "ADJUST",
		SourceType:   points.SourceAdminAdjust,
		SourceID:     fmt.Sprintf("adj_%d", userID),
		Description:  description,
		Status:       "CREDITED",
		CreatedAt:    time.Now(),
	}
	return s.pointsRepo.Create(tx)
}

// CreatePointsTransaction records a generic point movement for a user. It does
// NOT mutate the user's cached PointsBalance field (the balance is the net sum
// of all transactions); it only persists the row with the supplied
// BalanceAfter. An insufficient resulting balance is rejected and no row is
// written.
func (s *UserService) CreatePointsTransaction(userID uint64, amount int, txType, source, description string, operatorID uint64) error {
	// Use gorm.Expr for atomic balance update to avoid lost updates (B3 fix).
	if err := s.userRepo.Update(userID, map[string]interface{}{
		"points_balance": gorm.Expr("points_balance + ?", amount),
	}); err != nil {
		return err
	}

	// Re-read to get the new balance for the transaction record.
	user, err := s.userRepo.FindByID(userID)
	if err != nil {
		return err
	}
	balanceAfter := user.PointsBalance
	if balanceAfter < 0 {
		return fmt.Errorf("insufficient points balance")
	}

	tx := &model.PointsTransaction{
		UserID:       userID,
		Amount:       amount,
		BalanceAfter: balanceAfter,
		Type:         txType,
		SourceType:   source,
		SourceID:     fmt.Sprintf("tx_%d_%d", operatorID, time.Now().UnixNano()),
		Description:  description,
		Status:       "CREDITED",
		CreatedAt:    time.Now(),
	}
	return s.pointsRepo.Create(tx)
}

// ListPointsTransactions returns the authenticated user's points ledger with
// pagination. sourceType may be empty (all types) or a single exact value.
// 积分流水的 source_type 由各发放方写入，当前实际值包括
// REGISTRATION_BONUS / WECHAT_LOGIN_BONUS / RECYCLE_VERIFY / DAILY_BONUS /
// TASK_REWARD / PLANET_UNLOCK / INVITE_REWARD / EXCHANGE / ADMIN_ADJUST。
// 前端筛选器必须与这些值精确一致（见 PointsLedger.vue 与
// frontend-mini-program/src/tests/pointsLedgerFilters.test.js）。
func (s *UserService) ListPointsTransactions(userID uint64, page, pageSize int, sourceType string) ([]model.PointsTransaction, int64, error) {
	return s.pointsRepo.ListByUser(userID, page, pageSize, sourceType)
}
