package service

import (
	"time"

	"github.com/plastic-chain/backend/internal/domain/points"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"

	"gorm.io/gorm"
)

// 挑战奖励的积分流水来源标识。值本身定义在 domain/points（单一事实来源），
// 这里只做别名，避免第二份字面量漂移。
const ChallengeRewardSourceType = points.SourceChallengeReward

// ChallengeProgress is a user's standing within a single challenge.
type ChallengeProgress struct {
	Challenge *model.Challenge `json:"challenge"`
	Current   float64          `json:"current"`
	Target    float64          `json:"target"`
	// Percent is current/target*100, clamped to [0, 100].
	Percent   int  `json:"percent"`
	Completed bool `json:"completed"`
	// Awarded 表示奖励是否已经到账（含本次刚发的）。
	Awarded bool `json:"awarded"`
	// JustAwarded 表示这一条进度查询刚刚完成发放 —— 前端据此弹一次
	// 「+200 积分已到账」，而不是每次进页面都弹。
	JustAwarded bool `json:"just_awarded"`
}

// ChallengeService manages lightweight recycling challenges and participant
// progress.
type ChallengeService interface {
	// ListActive returns challenges currently in their active window.
	ListActive() ([]model.Challenge, error)
	// GetProgress returns the requesting user's progress on a challenge.
	// 若进度已达标且奖励尚未发放，会在本次调用内完成发放（懒结算）。
	GetProgress(userID, challengeID uint64) (*ChallengeProgress, error)
}

type challengeService struct {
	challengeRepo *repository.ChallengeRepository
	pointsRepo    *repository.PointsTransactionRepository
	carbonRepo    *repository.CarbonRepository
	claimRepo     *repository.ChallengeClaimRepository
	db            *gorm.DB
	now           func() time.Time
}

// NewChallengeService builds a ChallengeService backed by real repositories.
func NewChallengeService(
	challengeRepo *repository.ChallengeRepository,
	pointsRepo *repository.PointsTransactionRepository,
	carbonRepo *repository.CarbonRepository,
	claimRepo *repository.ChallengeClaimRepository,
	db *gorm.DB,
) ChallengeService {
	return &challengeService{
		challengeRepo: challengeRepo,
		pointsRepo:    pointsRepo,
		carbonRepo:    carbonRepo,
		claimRepo:     claimRepo,
		db:            db,
		now:           time.Now,
	}
}

// ListActive returns challenges whose active window covers now().
func (s *challengeService) ListActive() ([]model.Challenge, error) {
	return s.challengeRepo.ListActive()
}

// GetProgress computes the user's accumulated metric value within the challenge
// window, compares it against the target, and settles the reward if reached.
//
// 为什么在「查询进度」时结算：挑战的达标信号来自碳账户/积分流水这类权威
// 事实，没有单独的「提交挑战」动作，也不该为它硬造一个按钮。懒结算保证
// 用户任何一次打开挑战页都会把该发的钱发掉，且不依赖定时任务。
func (s *challengeService) GetProgress(userID, challengeID uint64) (*ChallengeProgress, error) {
	challenge, err := s.challengeRepo.GetByID(challengeID)
	if err != nil {
		return nil, err
	}

	current, err := s.currentValue(userID, challenge)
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

	progress := &ChallengeProgress{
		Challenge: challenge,
		Current:   current,
		Target:    challenge.Target,
		Percent:   percent,
		Completed: completed,
	}

	if completed {
		settled, justAwarded, awardErr := s.settleReward(userID, challenge)
		if awardErr != nil {
			return nil, awardErr
		}
		progress.Awarded = settled
		progress.JustAwarded = justAwarded
	} else if challenge.RewardPoints > 0 {
		// 未达标也要如实回答「发没发过」：数据被回滚过、或挑战结束后
		// 依据被改写时，页面不该凭空说「还没发」。
		if claim, claimErr := s.claimRepo.GetForUser(userID, challenge.ID); claimErr == nil && claim != nil {
			progress.Awarded = true
		}
	}

	return progress, nil
}

// currentValue 取用户在该挑战指标上的当前值。
func (s *challengeService) currentValue(userID uint64, challenge *model.Challenge) (float64, error) {
	switch challenge.Metric {
	case "carbon":
		return s.carbonRepo.CarbonForUser(userID)
	default: // points
		// 必须跳过挑战奖励本身：它是同一张流水表里的 EARN，
		// 算进来就会自己给自己加进度（见 repository 里的说明）。
		pts, err := s.pointsRepo.SumForUserInWindowExcluding(
			userID, challenge.StartAt, challenge.EndAt, []string{ChallengeRewardSourceType})
		if err != nil {
			return 0, err
		}
		return float64(pts), nil
	}
}

// settleReward 幂等地把挑战奖励发到积分账户。
//
// 顺序是「先插唯一领取行、再记流水」，两者同一事务：并发重复请求里只有一个
// 能插进 claim，另一个 RowsAffected=0 直接返回「已发放」，不会双发。
func (s *challengeService) settleReward(userID uint64, challenge *model.Challenge) (awarded bool, justAwarded bool, err error) {
	if challenge.RewardPoints <= 0 {
		return false, false, nil
	}

	tx := s.db.Begin()
	if tx.Error != nil {
		return false, false, tx.Error
	}
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			panic(r)
		}
	}()

	claim := &model.ChallengeClaim{
		UserID:       userID,
		ChallengeID:  challenge.ID,
		RewardPoints: challenge.RewardPoints,
		ClaimedAt:    s.now(),
	}
	inserted, insertErr := s.claimRepo.InsertTx(tx, claim)
	if insertErr != nil {
		tx.Rollback()
		return false, false, insertErr
	}
	if !inserted {
		tx.Rollback()
		return true, false, nil
	}

	desc := "完成挑战「" + challenge.Title + "」奖励"
	sourceID := "challenge:" + itoa(challenge.ID)
	if _, earnErr := s.pointsRepo.AddEarnTx(tx, userID, challenge.RewardPoints, ChallengeRewardSourceType, sourceID, desc); earnErr != nil {
		tx.Rollback()
		return false, false, earnErr
	}

	if commitErr := tx.Commit().Error; commitErr != nil {
		return false, false, commitErr
	}
	return true, true, nil
}

// itoa 避免为一次格式化引入 strconv 依赖噪音（id 是正整数）。
func itoa(v uint64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
