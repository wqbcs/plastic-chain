package service

import (
	"testing"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func newTestChallengeService(t *testing.T, db *gorm.DB) ChallengeService {
	t.Helper()
	challengeRepo := repository.NewChallengeRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	claimRepo := repository.NewChallengeClaimRepository(db)
	return NewChallengeService(challengeRepo, pointsRepo, carbonRepo, claimRepo, db)
}

// TestChallengeQueries_RepoErrorPropagates pins the challenge read failure contract:
// with a closed SQL handle the active list and progress queries must return the
// repo error, a nil slice and nil progress view.
func TestChallengeQueries_RepoErrorPropagates(t *testing.T) {
	db := setupTestDB(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())
	svc := newTestChallengeService(t, db)

	rows, err := svc.ListActive()
	require.Error(t, err, "expected active list error to propagate")
	require.Nil(t, rows)

	prog, err := svc.GetProgress(1, 1)
	require.Error(t, err, "expected progress query error to propagate")
	require.Nil(t, prog)
}

func TestChallengeService_ListActive(t *testing.T) {
	db := setupTestDB(t)
	now := time.Now()
	active := model.Challenge{Title: "A", Metric: "points", Target: 100, StartAt: now.Add(-24 * time.Hour), EndAt: now.Add(24 * time.Hour), Status: "ACTIVE"}
	expired := model.Challenge{Title: "E", Metric: "points", Target: 100, StartAt: now.Add(-48 * time.Hour), EndAt: now.Add(-time.Hour), Status: "ENDED"}
	if err := db.Create(&active).Error; err != nil {
		t.Fatalf("create active: %v", err)
	}
	if err := db.Create(&expired).Error; err != nil {
		t.Fatalf("create expired: %v", err)
	}
	svc := newTestChallengeService(t, db)
	list, err := svc.ListActive()
	if err != nil {
		t.Fatalf("ListActive: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected exactly 1 active challenge, got %d", len(list))
	}
	if list[0].Title != "A" {
		t.Errorf("expected active challenge A, got %s", list[0].Title)
	}
}

func TestChallengeService_GetProgress_PointsMetric(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	svc := newTestChallengeService(t, db)

	u := &model.User{OpenID: "chg_pts", Nickname: "Cp"}
	if err := userRepo.Create(u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	now := time.Now()
	ch := model.Challenge{Title: "P", Metric: "points", Target: 100, StartAt: now.Add(-24 * time.Hour), EndAt: now.Add(24 * time.Hour), Status: "ACTIVE"}
	if err := db.Create(&ch).Error; err != nil {
		t.Fatalf("create challenge: %v", err)
	}
	// 50 points within the window => 50% progress, not completed.
	if err := pointsRepo.Create(&model.PointsTransaction{UserID: u.ID, Amount: 50, Type: "EARN", SourceType: "TEST", Status: "CREDITED", CreatedAt: now}); err != nil {
		t.Fatalf("create txn: %v", err)
	}
	prog, err := svc.GetProgress(u.ID, ch.ID)
	if err != nil {
		t.Fatalf("GetProgress: %v", err)
	}
	if prog.Current != 50 {
		t.Errorf("current expected 50, got %v", prog.Current)
	}
	if prog.Percent != 50 {
		t.Errorf("percent expected 50, got %d", prog.Percent)
	}
	if prog.Completed {
		t.Error("should not be completed at 50/100")
	}
}

func TestChallengeService_GetProgress_Completed(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	svc := newTestChallengeService(t, db)

	u := &model.User{OpenID: "chg_done", Nickname: "Cd"}
	if err := userRepo.Create(u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	now := time.Now()
	ch := model.Challenge{Title: "D", Metric: "points", Target: 100, StartAt: now.Add(-24 * time.Hour), EndAt: now.Add(24 * time.Hour), Status: "ACTIVE"}
	if err := db.Create(&ch).Error; err != nil {
		t.Fatalf("create challenge: %v", err)
	}
	if err := pointsRepo.Create(&model.PointsTransaction{UserID: u.ID, Amount: 150, Type: "EARN", SourceType: "TEST", Status: "CREDITED", CreatedAt: now}); err != nil {
		t.Fatalf("create txn: %v", err)
	}
	prog, err := svc.GetProgress(u.ID, ch.ID)
	if err != nil {
		t.Fatalf("GetProgress: %v", err)
	}
	if !prog.Completed {
		t.Error("should be completed at 150/100")
	}
	if prog.Percent != 100 {
		t.Errorf("percent expected 100, got %d", prog.Percent)
	}
}

func TestChallengeService_GetProgress_CarbonMetric(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	svc := newTestChallengeService(t, db)

	u := &model.User{OpenID: "chg_carbon", Nickname: "Cc"}
	if err := userRepo.Create(u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	// 60kg carbon reduction => exceeds the 50kg target.
	if err := carbonRepo.Create(&model.CarbonAccount{UserID: u.ID, TotalCarbonReductionKg: 60}); err != nil {
		t.Fatalf("create carbon account: %v", err)
	}
	now := time.Now()
	ch := model.Challenge{Title: "C", Metric: "carbon", Target: 50, StartAt: now.Add(-24 * time.Hour), EndAt: now.Add(24 * time.Hour), Status: "ACTIVE"}
	if err := db.Create(&ch).Error; err != nil {
		t.Fatalf("create challenge: %v", err)
	}
	prog, err := svc.GetProgress(u.ID, ch.ID)
	if err != nil {
		t.Fatalf("GetProgress: %v", err)
	}
	if prog.Current < 50 {
		t.Errorf("current expected >= 50, got %v", prog.Current)
	}
	if !prog.Completed {
		t.Error("carbon challenge should be completed at 60/50")
	}
}

// 达标即发：首次查进度要真的把 reward_points 打进积分账户，
// 并留下一条可追溯的流水（否则页面上的「奖励 200 积分」是空头支票）。
func TestChallengeService_RewardPaidOnCompletion(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	svc := newTestChallengeService(t, db)

	u := &model.User{OpenID: "chg_reward", Nickname: "Cr"}
	if err := userRepo.Create(u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	now := time.Now()
	ch := model.Challenge{Title: "R", Metric: "points", Target: 100, RewardPoints: 200, StartAt: now.Add(-24 * time.Hour), EndAt: now.Add(24 * time.Hour), Status: "ACTIVE"}
	if err := db.Create(&ch).Error; err != nil {
		t.Fatalf("create challenge: %v", err)
	}
	if err := pointsRepo.Create(&model.PointsTransaction{UserID: u.ID, Amount: 150, Type: "EARN", SourceType: "TEST", Status: "CREDITED", CreatedAt: now}); err != nil {
		t.Fatalf("create txn: %v", err)
	}

	prog, err := svc.GetProgress(u.ID, ch.ID)
	if err != nil {
		t.Fatalf("GetProgress: %v", err)
	}
	if !prog.Completed {
		t.Fatal("150/100 必须判定为已完成")
	}
	if !prog.Awarded || !prog.JustAwarded {
		t.Fatalf("首次达标查询必须完成发放并标记 just_awarded, got awarded=%v just=%v", prog.Awarded, prog.JustAwarded)
	}

	var reward model.PointsTransaction
	if err := db.Where("user_id = ? AND source_type = ?", u.ID, ChallengeRewardSourceType).First(&reward).Error; err != nil {
		t.Fatalf("必须落一条挑战奖励流水: %v", err)
	}
	if reward.Amount != 200 {
		t.Errorf("奖励金额应为 challenges.reward_points=200, got %d", reward.Amount)
	}
	if reward.SourceID != "challenge:"+itoa(ch.ID) {
		t.Errorf("source_id 必须能回溯到挑战, got %s", reward.SourceID)
	}

	var fresh model.User
	if err := db.First(&fresh, u.ID).Error; err != nil {
		t.Fatalf("reload user: %v", err)
	}
	if fresh.PointsBalance != reward.BalanceAfter {
		t.Errorf("用户余额必须与流水 balance_after 一致: user=%d txn=%d", fresh.PointsBalance, reward.BalanceAfter)
	}
}

// 重复查询不能重复发钱：第二、第三次只能拿到 awarded=true / just=false。
func TestChallengeService_RewardIsIdempotent(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	svc := newTestChallengeService(t, db)

	u := &model.User{OpenID: "chg_idem", Nickname: "Ci"}
	if err := userRepo.Create(u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	now := time.Now()
	ch := model.Challenge{Title: "I", Metric: "points", Target: 100, RewardPoints: 200, StartAt: now.Add(-24 * time.Hour), EndAt: now.Add(24 * time.Hour), Status: "ACTIVE"}
	if err := db.Create(&ch).Error; err != nil {
		t.Fatalf("create challenge: %v", err)
	}
	if err := pointsRepo.Create(&model.PointsTransaction{UserID: u.ID, Amount: 150, Type: "EARN", SourceType: "TEST", Status: "CREDITED", CreatedAt: now}); err != nil {
		t.Fatalf("create txn: %v", err)
	}

	for i := 0; i < 3; i++ {
		prog, err := svc.GetProgress(u.ID, ch.ID)
		if err != nil {
			t.Fatalf("GetProgress #%d: %v", i+1, err)
		}
		if !prog.Awarded {
			t.Errorf("第 %d 次查询应仍视为已发放", i+1)
		}
		if i > 0 && prog.JustAwarded {
			t.Errorf("第 %d 次查询不能再标记 just_awarded（会导致前端反复弹到账）", i+1)
		}
	}

	var cnt int64
	if err := db.Model(&model.PointsTransaction{}).Where("user_id = ? AND source_type = ?", u.ID, ChallengeRewardSourceType).Count(&cnt).Error; err != nil {
		t.Fatalf("count reward: %v", err)
	}
	if cnt != 1 {
		t.Fatalf("奖励流水必须恰好 1 条，实际 %d 条", cnt)
	}

	var claims int64
	if err := db.Model(&model.ChallengeClaim{}).Where("user_id = ? AND challenge_id = ?", u.ID, ch.ID).Count(&claims).Error; err != nil {
		t.Fatalf("count claim: %v", err)
	}
	if claims != 1 {
		t.Fatalf("challenge_claims 必须恰好 1 行，实际 %d", claims)
	}
}

// 未达标不发钱，且不能凭空给出「已发放」的说法。
func TestChallengeService_NoRewardBeforeCompletion(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	svc := newTestChallengeService(t, db)

	u := &model.User{OpenID: "chg_short", Nickname: "Cs"}
	if err := userRepo.Create(u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	now := time.Now()
	ch := model.Challenge{Title: "S", Metric: "points", Target: 500, RewardPoints: 300, StartAt: now.Add(-24 * time.Hour), EndAt: now.Add(24 * time.Hour), Status: "ACTIVE"}
	if err := db.Create(&ch).Error; err != nil {
		t.Fatalf("create challenge: %v", err)
	}
	if err := pointsRepo.Create(&model.PointsTransaction{UserID: u.ID, Amount: 90, Type: "EARN", SourceType: "TEST", Status: "CREDITED", CreatedAt: now}); err != nil {
		t.Fatalf("create txn: %v", err)
	}

	prog, err := svc.GetProgress(u.ID, ch.ID)
	if err != nil {
		t.Fatalf("GetProgress: %v", err)
	}
	if prog.Awarded || prog.JustAwarded {
		t.Errorf("90/500 不该说已发放, awarded=%v just=%v", prog.Awarded, prog.JustAwarded)
	}
	var cnt int64
	db.Model(&model.PointsTransaction{}).Where("user_id = ? AND source_type = ?", u.ID, ChallengeRewardSourceType).Count(&cnt)
	if cnt != 0 {
		t.Fatalf("未达标不能产生奖励流水，实际 %d 条", cnt)
	}
}

// 奖励为 0 的挑战（纯展示型）不该产生空流水，也不该建领取行。
func TestChallengeService_ZeroRewardNoClaim(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	svc := newTestChallengeService(t, db)

	u := &model.User{OpenID: "chg_noreward", Nickname: "Cn"}
	if err := userRepo.Create(u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	now := time.Now()
	ch := model.Challenge{Title: "N", Metric: "points", Target: 10, RewardPoints: 0, StartAt: now.Add(-24 * time.Hour), EndAt: now.Add(24 * time.Hour), Status: "ACTIVE"}
	if err := db.Create(&ch).Error; err != nil {
		t.Fatalf("create challenge: %v", err)
	}
	if err := pointsRepo.Create(&model.PointsTransaction{UserID: u.ID, Amount: 50, Type: "EARN", SourceType: "TEST", Status: "CREDITED", CreatedAt: now}); err != nil {
		t.Fatalf("create txn: %v", err)
	}

	if _, err := svc.GetProgress(u.ID, ch.ID); err != nil {
		t.Fatalf("GetProgress: %v", err)
	}
	var claims int64
	db.Model(&model.ChallengeClaim{}).Where("user_id = ?", u.ID).Count(&claims)
	if claims != 0 {
		t.Fatalf("reward_points=0 不该建领取行，实际 %d", claims)
	}
	var cnt int64
	db.Model(&model.PointsTransaction{}).Where("user_id = ? AND source_type = ?", u.ID, ChallengeRewardSourceType).Count(&cnt)
	if cnt != 0 {
		t.Fatalf("reward_points=0 不该产生流水，实际 %d", cnt)
	}
}

// 挑战奖励不能算进自己的进度：否则发一次奖就等于白送一段进度，
// 「冲到 500 分」的进度条会被奖励自己推着走。
func TestChallengeService_RewardDoesNotInflateOwnProgress(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	svc := newTestChallengeService(t, db)

	u := &model.User{OpenID: "chg_selffeed", Nickname: "Cf"}
	if err := userRepo.Create(u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	now := time.Now()
	ch := model.Challenge{Title: "F", Metric: "points", Target: 100, RewardPoints: 200, StartAt: now.Add(-24 * time.Hour), EndAt: now.Add(24 * time.Hour), Status: "ACTIVE"}
	if err := db.Create(&ch).Error; err != nil {
		t.Fatalf("create challenge: %v", err)
	}
	if err := pointsRepo.Create(&model.PointsTransaction{UserID: u.ID, Amount: 120, Type: "EARN", SourceType: "TEST", Status: "CREDITED", CreatedAt: now}); err != nil {
		t.Fatalf("create txn: %v", err)
	}

	first, err := svc.GetProgress(u.ID, ch.ID)
	if err != nil {
		t.Fatalf("GetProgress: %v", err)
	}
	if first.Current != 120 {
		t.Fatalf("首次查询进度应为 120（尚未发奖）, got %v", first.Current)
	}

	second, err := svc.GetProgress(u.ID, ch.ID)
	if err != nil {
		t.Fatalf("GetProgress #2: %v", err)
	}
	if second.Current != 120 {
		t.Fatalf("发奖后进度仍应为 120（奖励不算进挑战进度）, got %v", second.Current)
	}
	if second.Percent != 100 {
		t.Fatalf("percent 必须封顶 100, got %d", second.Percent)
	}
}

func TestChallengeService_GetProgress_ZeroTarget(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	svc := newTestChallengeService(t, db)

	u := &model.User{OpenID: "chg_zero", Nickname: "Cz"}
	if err := userRepo.Create(u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	now := time.Now()
	ch := model.Challenge{Title: "Z", Metric: "points", Target: 0, StartAt: now.Add(-24 * time.Hour), EndAt: now.Add(24 * time.Hour), Status: "ACTIVE"}
	if err := db.Create(&ch).Error; err != nil {
		t.Fatalf("create challenge: %v", err)
	}
	prog, err := svc.GetProgress(u.ID, ch.ID)
	if err != nil {
		t.Fatalf("GetProgress: %v", err)
	}
	if prog.Percent < 0 || prog.Percent > 100 {
		t.Errorf("percent must be clamped to [0,100], got %d", prog.Percent)
	}
}
