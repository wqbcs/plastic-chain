package service

import (
	"testing"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
)

// TestLeaderboardQueries_RepoErrorPropagates pins the query failure contract:
// with a closed SQL handle both the top-N query and the single-user rank query
// must return the repo error rather than a zeroed board or rank.
func TestLeaderboardQueries_RepoErrorPropagates(t *testing.T) {
	db := setupTestDB(t)
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("underlying sql.DB: %v", err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatalf("close sqlDB: %v", err)
	}

	svc := NewLeaderboardService(
		repository.NewUserRepository(db),
		repository.NewPointsTransactionRepository(db),
		repository.NewCarbonRepository(db),
	)

	entries, err := svc.GetTop(MetricPoints, 10)
	if err == nil {
		t.Fatal("expected top-N query error to propagate, got nil err")
	}
	if entries != nil {
		t.Fatal("expected nil entries on failure")
	}

	rank, score, err := svc.GetRank(1, MetricPoints)
	if err == nil {
		t.Fatal("expected rank query error to propagate, got nil err")
	}
	if rank != 0 || score != 0 {
		t.Fatalf("expected zeroed rank/score on failure, got %d / %v", rank, score)
	}
}

func TestLeaderboardTopNOrdering(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)

	alice := &model.User{OpenID: "lb_alice", Nickname: "Alice", Status: "ACTIVE"}
	bob := &model.User{OpenID: "lb_bob", Nickname: "Bob", Status: "ACTIVE"}
	carol := &model.User{OpenID: "lb_carol", Nickname: "Carol", Status: "ACTIVE"}
	for _, u := range []*model.User{alice, bob, carol} {
		if err := userRepo.Create(u); err != nil {
			t.Fatalf("create user: %v", err)
		}
	}

	seedPoints(t, pointsRepo, alice.ID, 300)
	seedPoints(t, pointsRepo, bob.ID, 100)
	seedPoints(t, pointsRepo, carol.ID, 200)

	svc := NewLeaderboardService(userRepo, pointsRepo, carbonRepo)
	entries, err := svc.GetTop(MetricPoints, 10)
	if err != nil {
		t.Fatalf("GetTop: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(entries))
	}
	if entries[0].UserID != alice.ID || entries[0].Score != 300 {
		t.Fatalf("expected rank1 Alice(300), got %d(%.0f)", entries[0].UserID, entries[0].Score)
	}
	if entries[1].UserID != carol.ID || entries[1].Score != 200 {
		t.Fatalf("expected rank2 Carol(200), got %d(%.0f)", entries[1].UserID, entries[1].Score)
	}
	if entries[2].UserID != bob.ID || entries[2].Score != 100 {
		t.Fatalf("expected rank3 Bob(100), got %d(%.0f)", entries[2].UserID, entries[2].Score)
	}
	if entries[0].Nickname != "Alice" {
		t.Fatalf("expected nickname Alice, got %s", entries[0].Nickname)
	}
}

func TestLeaderboardCarbonRanking(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)

	x := &model.User{OpenID: "lb_cx", Nickname: "X", Status: "ACTIVE"}
	y := &model.User{OpenID: "lb_cy", Nickname: "Y", Status: "ACTIVE"}
	if err := userRepo.Create(x); err != nil {
		t.Fatalf("create x: %v", err)
	}
	if err := userRepo.Create(y); err != nil {
		t.Fatalf("create y: %v", err)
	}
	// X 30kg, Y 70kg -> Y ranks first.
	if err := db.Create(&model.CarbonAccount{UserID: x.ID, TotalCarbonReductionKg: 30}).Error; err != nil {
		t.Fatalf("carbon x: %v", err)
	}
	if err := db.Create(&model.CarbonAccount{UserID: y.ID, TotalCarbonReductionKg: 70}).Error; err != nil {
		t.Fatalf("carbon y: %v", err)
	}

	svc := NewLeaderboardService(userRepo, pointsRepo, carbonRepo)
	entries, err := svc.GetTop(MetricCarbon, 10)
	if err != nil {
		t.Fatalf("GetTop carbon: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}
	if entries[0].UserID != y.ID || entries[0].Score != 70 {
		t.Fatalf("expected rank1 Y(70), got %d(%.0f)", entries[0].UserID, entries[0].Score)
	}
	if entries[1].UserID != x.ID || entries[1].Score != 30 {
		t.Fatalf("expected rank2 X(30), got %d(%.0f)", entries[1].UserID, entries[1].Score)
	}
}

func TestLeaderboardRank(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)

	dave := &model.User{OpenID: "lb_dave", Nickname: "Dave", Status: "ACTIVE"}
	if err := userRepo.Create(dave); err != nil {
		t.Fatalf("create: %v", err)
	}
	seedPoints(t, pointsRepo, dave.ID, 50)

	svc := NewLeaderboardService(userRepo, pointsRepo, carbonRepo)
	rank, score, err := svc.GetRank(dave.ID, MetricPoints)
	if err != nil {
		t.Fatalf("GetRank: %v", err)
	}
	if rank != 1 || score != 50 {
		t.Fatalf("expected rank 1 score 50, got rank %d score %.0f", rank, score)
	}

	rank2, _, err := svc.GetRank(999999, MetricPoints)
	if err != nil {
		t.Fatalf("GetRank unknown: %v", err)
	}
	if rank2 != 2 {
		t.Fatalf("expected unknown user rank 2 (below the 1 ranked), got %d", rank2)
	}
}

func TestChallengeProgress(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	challengeRepo := repository.NewChallengeRepository(db)

	user := &model.User{OpenID: "ch_user", Nickname: "U", Status: "ACTIVE"}
	if err := userRepo.Create(user); err != nil {
		t.Fatalf("create: %v", err)
	}

	now := time.Now()
	ch := model.Challenge{
		Title:        "积分冲刺",
		Metric:       "points",
		Target:       100,
		RewardPoints: 100,
		StartAt:      now.Add(-time.Hour),
		EndAt:        now.Add(time.Hour),
		Status:       "ACTIVE",
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := challengeRepo.Create(&ch); err != nil {
		t.Fatalf("create challenge: %v", err)
	}

	seedPointsAt(t, pointsRepo, user.ID, 40, now.Add(-10*time.Minute))
	seedPointsAt(t, pointsRepo, user.ID, 999, now.Add(-48*time.Hour))

	svc := NewChallengeService(challengeRepo, pointsRepo, carbonRepo, repository.NewChallengeClaimRepository(db), db)
	progress, err := svc.GetProgress(user.ID, ch.ID)
	if err != nil {
		t.Fatalf("GetProgress: %v", err)
	}
	if progress.Target != 100 {
		t.Fatalf("expected target 100, got %.0f", progress.Target)
	}
	if progress.Current != 40 {
		t.Fatalf("expected current 40 (only in-window points), got %.0f", progress.Current)
	}
	if progress.Percent != 40 {
		t.Fatalf("expected percent 40, got %d", progress.Percent)
	}
	if progress.Completed {
		t.Fatal("expected challenge not completed at 40/100")
	}
}

func TestChallengeProgressCompleted(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	challengeRepo := repository.NewChallengeRepository(db)

	user := &model.User{OpenID: "ch_user2", Nickname: "U2", Status: "ACTIVE"}
	if err := userRepo.Create(user); err != nil {
		t.Fatalf("create: %v", err)
	}

	now := time.Now()
	ch := model.Challenge{
		Title:        "积分冲刺2",
		Metric:       "points",
		Target:       100,
		RewardPoints: 100,
		StartAt:      now.Add(-time.Hour),
		EndAt:        now.Add(time.Hour),
		Status:       "ACTIVE",
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := challengeRepo.Create(&ch); err != nil {
		t.Fatalf("create challenge: %v", err)
	}
	seedPointsAt(t, pointsRepo, user.ID, 150, now.Add(-10*time.Minute))

	svc := NewChallengeService(challengeRepo, pointsRepo, carbonRepo, repository.NewChallengeClaimRepository(db), db)
	progress, err := svc.GetProgress(user.ID, ch.ID)
	if err != nil {
		t.Fatalf("GetProgress: %v", err)
	}
	if !progress.Completed {
		t.Fatal("expected challenge completed at 150/100")
	}
	if progress.Percent != 100 {
		t.Fatalf("expected percent clamped to 100, got %d", progress.Percent)
	}
}

// seedPoints records a CREDITED points transaction for a user.
func seedPoints(t *testing.T, repo *repository.PointsTransactionRepository, userID uint64, amount int) {
	t.Helper()
	seedPointsAt(t, repo, userID, amount, time.Now())
}

func seedPointsAt(t *testing.T, repo *repository.PointsTransactionRepository, userID uint64, amount int, at time.Time) {
	t.Helper()
	txn := &model.PointsTransaction{
		UserID:       userID,
		Amount:       amount,
		BalanceAfter: amount,
		Type:         "EARN",
		SourceType:   "TEST",
		SourceID:     "test",
		Description:  "test seed",
		Status:       "CREDITED",
		CreatedAt:    at,
	}
	if err := repo.Create(txn); err != nil {
		t.Fatalf("seed points: %v", err)
	}
}
