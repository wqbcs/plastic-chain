package service

import (
	"testing"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"gorm.io/gorm"
)

func newTestChallengeService(t *testing.T, db *gorm.DB) ChallengeService {
	t.Helper()
	challengeRepo := repository.NewChallengeRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	return NewChallengeService(challengeRepo, pointsRepo, carbonRepo)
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
