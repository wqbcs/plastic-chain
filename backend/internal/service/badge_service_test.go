package service

import (
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"gorm.io/gorm"
)

func newTestBadgeService(t *testing.T, db *gorm.DB) BadgeService {
	t.Helper()
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	recoveryRepo := repository.NewRecyclingOrderRepository(db)
	leaderboard := NewLeaderboardService(userRepo, pointsRepo, carbonRepo)
	inviteRepo := repository.NewInviteRelationRepository(db)
	inviteSvc := NewInviteService(inviteRepo, userRepo, pointsRepo)
	return NewBadgeService(recoveryRepo, userRepo, leaderboard, inviteSvc)
}

func findBadge(badges []Badge, key string) (Badge, bool) {
	for _, b := range badges {
		if b.Key == key {
			return b, true
		}
	}
	return Badge{}, false
}

func TestBadgeService_Compute_NoBadges(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	svc := newTestBadgeService(t, db)

	u := &model.User{OpenID: "badge_none", Nickname: "Nb"}
	if err := userRepo.Create(u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	badges, err := svc.Compute(u.ID)
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	// first_recycle / heavy_recycler / inviter are all driven by real activity
	// and must be absent for a fresh user.
	for _, key := range []string{"first_recycle", "heavy_recycler", "inviter"} {
		if b, ok := findBadge(badges, key); !ok || b.Earned {
			t.Errorf("badge %s should not be earned for a fresh user", key)
		}
	}
	// top_ten is rank-based: a lone user with 0 points ranks #1 via
	// GetRank (rank = 1 + count of strictly-higher scores), so it is trivially
	// earned. This documents the existing leaderboard behaviour.
	if b, ok := findBadge(badges, "top_ten"); !ok || !b.Earned {
		t.Errorf("top_ten should be earned (rank 1 for a lone user)")
	}
}

func TestBadgeService_Compute_FirstRecycle(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	svc := newTestBadgeService(t, db)

	u := &model.User{OpenID: "badge_first", Nickname: "Fr"}
	if err := userRepo.Create(u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	// One verified recycling order => first_recycle earned.
	if err := db.Create(&model.RecyclingOrder{UserId: u.ID, Status: "VERIFIED", WeightKg: 5}).Error; err != nil {
		t.Fatalf("create order: %v", err)
	}
	badges, err := svc.Compute(u.ID)
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	if b, ok := findBadge(badges, "first_recycle"); !ok || !b.Earned {
		t.Error("first_recycle should be earned")
	}
	if b, ok := findBadge(badges, "heavy_recycler"); ok && b.Earned {
		t.Error("heavy_recycler should NOT be earned (0 kg)")
	}
}

func TestBadgeService_Compute_HeavyRecycler(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	svc := newTestBadgeService(t, db)

	u := &model.User{OpenID: "badge_heavy", Nickname: "Hv"}
	if err := userRepo.Create(u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	// total_recycled_kg >= 100 => heavy_recycler earned.
	if err := db.Model(&model.User{}).Where("id = ?", u.ID).Update("total_recycled_kg", 100).Error; err != nil {
		t.Fatalf("set kg: %v", err)
	}
	badges, err := svc.Compute(u.ID)
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	if b, ok := findBadge(badges, "heavy_recycler"); !ok || !b.Earned {
		t.Error("heavy_recycler should be earned (100kg)")
	}
}

func TestBadgeService_Compute_AllBadges(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	svc := newTestBadgeService(t, db)

	u := &model.User{OpenID: "badge_all", Nickname: "Al"}
	if err := userRepo.Create(u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	// first_recycle: one order
	if err := db.Create(&model.RecyclingOrder{UserId: u.ID, Status: "VERIFIED", WeightKg: 5}).Error; err != nil {
		t.Fatalf("create order: %v", err)
	}
	// heavy_recycler: 100kg
	if err := db.Model(&model.User{}).Where("id = ?", u.ID).Update("total_recycled_kg", 100).Error; err != nil {
		t.Fatalf("set kg: %v", err)
	}
	// top_ten: a single 9999-point transaction => rank 1
	if err := db.Create(&model.PointsTransaction{UserID: u.ID, Amount: 9999, Type: "EARN", SourceType: "TEST", Status: "CREDITED"}).Error; err != nil {
		t.Fatalf("create points: %v", err)
	}
	// inviter: three referral relations
	inviteRows := []model.InviteRelation{
		{InviterID: u.ID, InviteeID: 1001, Status: "REWARDED"},
		{InviterID: u.ID, InviteeID: 1002, Status: "REWARDED"},
		{InviterID: u.ID, InviteeID: 1003, Status: "REWARDED"},
	}
	for i := range inviteRows {
		if err := db.Create(&inviteRows[i]).Error; err != nil {
			t.Fatalf("create invite %d: %v", i, err)
		}
	}

	badges, err := svc.Compute(u.ID)
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	for _, key := range []string{"first_recycle", "heavy_recycler", "top_ten", "inviter"} {
		if b, ok := findBadge(badges, key); !ok || !b.Earned {
			t.Errorf("badge %s should be earned", key)
		}
	}
}
