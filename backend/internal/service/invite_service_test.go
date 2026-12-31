package service

import (
	"testing"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// newTestInviteService wires an InviteService with its repositories for tests.
func newTestInviteService(t *testing.T, db *gorm.DB) (InviteService, *repository.UserRepository, *repository.InviteRelationRepository) {
	t.Helper()
	userRepo := repository.NewUserRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	inviteRepo := repository.NewInviteRelationRepository(db)
	return NewInviteService(inviteRepo, userRepo, pointsRepo), userRepo, inviteRepo
}

// TestInviteStats_RepoErrorPropagates pins the referral read failure contract:
// with a closed SQL handle the invitee list and stats queries must return the
// repo error with a nil slice and nil stats view.
func TestInviteStats_RepoErrorPropagates(t *testing.T) {
	db := setupTestDB(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())
	svc, _, _ := newTestInviteService(t, db)

	rows, err := svc.ListInvitees(1, 10)
	require.Error(t, err, "expected invitee list error to propagate")
	require.Nil(t, rows)

	stats, err := svc.GetInviteStats(1)
	require.Error(t, err, "expected invite stats error to propagate")
	require.Nil(t, stats)
}

func TestListInviteesReturnsMaskedSummary(t *testing.T) {
	db := setupTestDB(t)
	inviteSvc, userRepo, inviteRepo := newTestInviteService(t, db)

	inviter := &model.User{OpenID: "list_inviter", Nickname: "I", Status: "ACTIVE"}
	if err := userRepo.Create(inviter); err != nil {
		t.Fatalf("create inviter: %v", err)
	}
	a := &model.User{OpenID: "list_a", Nickname: "A", Status: "ACTIVE"}
	b := &model.User{OpenID: "list_b", Nickname: "B", Status: "ACTIVE"}
	for _, u := range []*model.User{a, b} {
		if err := userRepo.Create(u); err != nil {
			t.Fatalf("create invitee: %v", err)
		}
	}

	older := time.Date(2026, 11, 1, 10, 0, 0, 0, time.Local)
	newer := time.Date(2026, 11, 2, 10, 0, 0, 0, time.Local)
	// a 已激活，b 待激活；b 的绑定时间更晚，应排在前面。
	if err := inviteRepo.Create(&model.InviteRelation{InviterID: inviter.ID, InviteeID: a.ID, Status: "REWARDED", InviteCode: inviter.InviteCode, CreatedAt: older}); err != nil {
		t.Fatalf("create relation a: %v", err)
	}
	if err := inviteRepo.Create(&model.InviteRelation{InviterID: inviter.ID, InviteeID: b.ID, Status: "PENDING", InviteCode: inviter.InviteCode, CreatedAt: newer}); err != nil {
		t.Fatalf("create relation b: %v", err)
	}

	list, err := inviteSvc.ListInvitees(inviter.ID, 20)
	if err != nil {
		t.Fatalf("ListInvitees failed: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("want 2 invitees, got %d", len(list))
	}
	if list[0].Nickname != "B" || list[0].IsActive {
		t.Fatalf("expect newest pending invitee first, got %+v", list[0])
	}
	if list[1].Nickname != "A" || !list[1].IsActive {
		t.Fatalf("expect older rewarded invitee second, got %+v", list[1])
	}
}

func TestListInviteesEmptyReturnsEmpty(t *testing.T) {
	db := setupTestDB(t)
	inviteSvc, userRepo, _ := newTestInviteService(t, db)

	inviter := &model.User{OpenID: "list_empty", Nickname: "E", Status: "ACTIVE"}
	if err := userRepo.Create(inviter); err != nil {
		t.Fatalf("create inviter: %v", err)
	}

	list, err := inviteSvc.ListInvitees(inviter.ID, 20)
	if err != nil {
		t.Fatalf("ListInvitees failed: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("want empty list, got %d", len(list))
	}
}

func TestBindInviteCreatesRelation(t *testing.T) {
	db := setupTestDB(t)
	inviteSvc, userRepo, inviteRepo := newTestInviteService(t, db)

	inviter := &model.User{OpenID: "inv_inviter", Nickname: "I", Status: "ACTIVE"}
	if err := userRepo.Create(inviter); err != nil {
		t.Fatalf("create inviter: %v", err)
	}

	invitee := &model.User{OpenID: "inv_invitee", Nickname: "E", Status: "ACTIVE"}
	if err := userRepo.Create(invitee); err != nil {
		t.Fatalf("create invitee: %v", err)
	}

	if err := inviteSvc.BindInvite(invitee.ID, inviter.InviteCode); err != nil {
		t.Fatalf("BindInvite failed: %v", err)
	}

	rel, err := inviteRepo.FindByInvitee(invitee.ID)
	if err != nil {
		t.Fatalf("relation not found: %v", err)
	}
	if rel.InviterID != inviter.ID {
		t.Fatalf("expected inviter %d, got %d", inviter.ID, rel.InviterID)
	}
	if rel.Status != "PENDING" {
		t.Fatalf("expected PENDING status, got %s", rel.Status)
	}
}

func TestBindInviteInvalidCode(t *testing.T) {
	db := setupTestDB(t)
	inviteSvc, userRepo, _ := newTestInviteService(t, db)

	invitee := &model.User{OpenID: "inv_invitee2", Nickname: "E2", Status: "ACTIVE"}
	if err := userRepo.Create(invitee); err != nil {
		t.Fatalf("create invitee: %v", err)
	}

	if err := inviteSvc.BindInvite(invitee.ID, "NOPE123"); err == nil {
		t.Fatal("expected error for invalid invite code")
	}
}

func TestBindInviteSelfRejected(t *testing.T) {
	db := setupTestDB(t)
	inviteSvc, userRepo, _ := newTestInviteService(t, db)

	user := &model.User{OpenID: "inv_self", Nickname: "S", Status: "ACTIVE"}
	if err := userRepo.Create(user); err != nil {
		t.Fatalf("create user: %v", err)
	}

	if err := inviteSvc.BindInvite(user.ID, user.InviteCode); err == nil {
		t.Fatal("expected error when inviting oneself")
	}
}

func TestBindInviteIdempotent(t *testing.T) {
	db := setupTestDB(t)
	inviteSvc, userRepo, inviteRepo := newTestInviteService(t, db)

	inviter := &model.User{OpenID: "inv_idem", Nickname: "I", Status: "ACTIVE"}
	if err := userRepo.Create(inviter); err != nil {
		t.Fatalf("create inviter: %v", err)
	}
	invitee := &model.User{OpenID: "inv_idem_e", Nickname: "E", Status: "ACTIVE"}
	if err := userRepo.Create(invitee); err != nil {
		t.Fatalf("create invitee: %v", err)
	}

	if err := inviteSvc.BindInvite(invitee.ID, inviter.InviteCode); err != nil {
		t.Fatalf("first bind: %v", err)
	}
	// Second bind is a no-op (idempotent).
	if err := inviteSvc.BindInvite(invitee.ID, inviter.InviteCode); err != nil {
		t.Fatalf("second bind should be no-op: %v", err)
	}
	rel, err := inviteRepo.FindByInvitee(invitee.ID)
	if err != nil {
		t.Fatalf("relation: %v", err)
	}
	if rel.InviterID != inviter.ID {
		t.Fatalf("expected single relation to inviter %d, got %d", inviter.ID, rel.InviterID)
	}
}

func TestRewardInviterFirstOrderOnly(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	recyclingRepo := repository.NewRecyclingOrderRepository(db)
	inviteRepo := repository.NewInviteRelationRepository(db)
	inviteSvc := NewInviteService(inviteRepo, userRepo, pointsRepo)
	recyclingSvc := NewRecyclingService(recyclingRepo, userRepo, carbonRepo, nil, nil, nil, nil, inviteSvc, nil, nil, nil, nil, nil, db)

	inviter := &model.User{OpenID: "rw_inviter", Nickname: "I", Status: "ACTIVE", PointsBalance: 100}
	if err := userRepo.Create(inviter); err != nil {
		t.Fatalf("create inviter: %v", err)
	}

	invitee := &model.User{OpenID: "rw_invitee", Nickname: "E", Status: "ACTIVE"}
	if err := userRepo.Create(invitee); err != nil {
		t.Fatalf("create invitee: %v", err)
	}
	if err := inviteSvc.BindInvite(invitee.ID, inviter.InviteCode); err != nil {
		t.Fatalf("bind: %v", err)
	}

	// First recycling order -> inviter should be rewarded exactly once.
	if _, err := recyclingSvc.SubmitOrder(invitee.ID, model.RecyclingOrderCreateRequest{
		MaterialType: "PET", WeightKg: 2.0, ImageBase64: "data",
	}); err != nil {
		t.Fatalf("submit first order: %v", err)
	}

	inviterAfter, _ := userRepo.FindByID(inviter.ID)
	if inviterAfter.PointsBalance != 100+DefaultInviteRewardPoints {
		t.Fatalf("expected inviter balance %d after reward, got %d", 100+DefaultInviteRewardPoints, inviterAfter.PointsBalance)
	}
	rel, err := inviteRepo.FindByInvitee(invitee.ID)
	if err != nil {
		t.Fatalf("relation: %v", err)
	}
	if rel.Status != "REWARDED" {
		t.Fatalf("expected REWARDED, got %s", rel.Status)
	}
	if rel.RewardPoints != DefaultInviteRewardPoints {
		t.Fatalf("expected reward %d, got %d", DefaultInviteRewardPoints, rel.RewardPoints)
	}

	// Second order -> must NOT double-reward.
	if _, err := recyclingSvc.SubmitOrder(invitee.ID, model.RecyclingOrderCreateRequest{
		MaterialType: "HDPE", WeightKg: 1.0, ImageBase64: "d",
	}); err != nil {
		t.Fatalf("submit second order: %v", err)
	}
	inviterFinal, _ := userRepo.FindByID(inviter.ID)
	if inviterFinal.PointsBalance != 100+DefaultInviteRewardPoints {
		t.Fatalf("expected no double reward (balance %d), got %d", 100+DefaultInviteRewardPoints, inviterFinal.PointsBalance)
	}
}

func TestRewardInviterNoRelationNoop(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	inviteRepo := repository.NewInviteRelationRepository(db)
	inviteSvc := NewInviteService(inviteRepo, userRepo, pointsRepo)

	user := &model.User{OpenID: "rw_norel", Nickname: "N", Status: "ACTIVE"}
	if err := userRepo.Create(user); err != nil {
		t.Fatalf("create user: %v", err)
	}
	// No invite relation -> no-op, no error.
	if err := inviteSvc.RewardInviterIfFirstOrder(user.ID); err != nil {
		t.Fatalf("expected no-op, got error: %v", err)
	}
}

func TestGetInviteStats(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	recyclingRepo := repository.NewRecyclingOrderRepository(db)
	inviteRepo := repository.NewInviteRelationRepository(db)
	inviteSvc := NewInviteService(inviteRepo, userRepo, pointsRepo)
	recyclingSvc := NewRecyclingService(recyclingRepo, userRepo, carbonRepo, nil, nil, nil, nil, inviteSvc, nil, nil, nil, nil, nil, db)

	inviter := &model.User{OpenID: "st_inviter", Nickname: "I", Status: "ACTIVE", PointsBalance: 100}
	if err := userRepo.Create(inviter); err != nil {
		t.Fatalf("create inviter: %v", err)
	}

	invitee := &model.User{OpenID: "st_invitee", Nickname: "E", Status: "ACTIVE"}
	if err := userRepo.Create(invitee); err != nil {
		t.Fatalf("create invitee: %v", err)
	}
	if err := inviteSvc.BindInvite(invitee.ID, inviter.InviteCode); err != nil {
		t.Fatalf("bind: %v", err)
	}
	if _, err := recyclingSvc.SubmitOrder(invitee.ID, model.RecyclingOrderCreateRequest{
		MaterialType: "PET", WeightKg: 2.0, ImageBase64: "data",
	}); err != nil {
		t.Fatalf("submit order: %v", err)
	}

	stats, err := inviteSvc.GetInviteStats(inviter.ID)
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if stats.InvitedTotal != 1 {
		t.Fatalf("expected invited_total 1, got %d", stats.InvitedTotal)
	}
	if stats.RewardedCount != 1 {
		t.Fatalf("expected rewarded_count 1, got %d", stats.RewardedCount)
	}
	if stats.EarnedPoints != DefaultInviteRewardPoints {
		t.Fatalf("expected earned %d, got %d", DefaultInviteRewardPoints, stats.EarnedPoints)
	}
}
