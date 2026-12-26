package service

import (
	"errors"
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/errcode"
)

func TestSubmitOrder(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	recyclingRepo := repository.NewRecyclingOrderRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	inviteRepo := repository.NewInviteRelationRepository(db)
	inviteSvc := NewInviteService(inviteRepo, userRepo, pointsRepo)

	user := &model.User{OpenID: "r_user", Nickname: "R", Status: "ACTIVE"}
	if err := userRepo.Create(user); err != nil {
		t.Fatalf("create user: %v", err)
	}

	svc := NewRecyclingService(recyclingRepo, userRepo, carbonRepo, nil, nil, nil, nil, inviteSvc, nil, nil, nil, nil, nil, db)

	order, err := svc.SubmitOrder(user.ID, model.RecyclingOrderCreateRequest{
		MaterialType: "PET",
		WeightKg:     2.5,
		ImageBase64:  "data",
	})
	if err != nil {
		t.Fatalf("SubmitOrder failed: %v", err)
	}
	if order.ID == 0 {
		t.Fatal("expected order ID to be assigned")
	}
	if order.VerifyCode == "" {
		t.Fatal("expected a verification code")
	}
	if order.Status != "PENDING_VERIFY" {
		t.Fatalf("expected status PENDING_VERIFY, got %s", order.Status)
	}
	if order.CarbonScore <= 0 {
		t.Fatalf("expected positive carbon score, got %f", order.CarbonScore)
	}

	// Create a second order for pagination checks.
	if _, err := svc.SubmitOrder(user.ID, model.RecyclingOrderCreateRequest{
		MaterialType: "HDPE",
		WeightKg:     1.0,
		ImageBase64:  "d",
	}); err != nil {
		t.Fatalf("second SubmitOrder failed: %v", err)
	}

	orders, total, err := svc.GetUserOrders(user.ID, 1, 10)
	if err != nil {
		t.Fatalf("GetUserOrders failed: %v", err)
	}
	if total != 2 {
		t.Fatalf("expected total 2 orders, got %d", total)
	}
	if len(orders) != 2 {
		t.Fatalf("expected 2 orders returned, got %d", len(orders))
	}

	// Pagination: page 2 should be empty but total unchanged.
	_, total2, err := svc.GetUserOrders(user.ID, 2, 10)
	if err != nil {
		t.Fatalf("GetUserOrders page2 failed: %v", err)
	}
	if total2 != 2 {
		t.Fatalf("expected total still 2 on page 2, got %d", total2)
	}
}

func TestGetUserOrdersEmpty(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	recyclingRepo := repository.NewRecyclingOrderRepository(db)

	user := &model.User{OpenID: "r_user_empty", Nickname: "E", Status: "ACTIVE"}
	if err := userRepo.Create(user); err != nil {
		t.Fatalf("create user: %v", err)
	}
	svc := NewRecyclingService(recyclingRepo, userRepo, carbonRepo, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, db)

	orders, total, err := svc.GetUserOrders(user.ID, 1, 10)
	if err != nil {
		t.Fatalf("GetUserOrders failed: %v", err)
	}
	if total != 0 || len(orders) != 0 {
		t.Fatalf("expected 0 orders, got total=%d len=%d", total, len(orders))
	}
}

// TestSubmitOrder_RejectsNonPositiveWeight guards the service boundary: a
// zero/negative declared weight must be rejected with ErrInvalidParam and must
// not persist an order, even if a caller bypasses the handler's binding tag.
func TestSubmitOrder_RejectsNonPositiveWeight(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	recyclingRepo := repository.NewRecyclingOrderRepository(db)
	svc := NewRecyclingService(recyclingRepo, userRepo, carbonRepo, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, db)

	user := &model.User{OpenID: "r_user_weight", Nickname: "W", Status: "ACTIVE"}
	if err := userRepo.Create(user); err != nil {
		t.Fatalf("create user: %v", err)
	}

	for _, w := range []float64{0, -1, -0.5} {
		_, err := svc.SubmitOrder(user.ID, model.RecyclingOrderCreateRequest{
			MaterialType: "PET",
			WeightKg:     w,
		})
		if !errors.Is(err, errcode.ErrInvalidParam) {
			t.Fatalf("weight %v: expected ErrInvalidParam, got %v", w, err)
		}
	}

	orders, total, err := svc.GetUserOrders(user.ID, 1, 10)
	if err != nil {
		t.Fatalf("GetUserOrders failed: %v", err)
	}
	if total != 0 || len(orders) != 0 {
		t.Fatalf("expected no persisted order, got total=%d len=%d", total, len(orders))
	}
}
