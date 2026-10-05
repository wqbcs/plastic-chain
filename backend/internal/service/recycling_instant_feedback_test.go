package service

import (
	"testing"

	"github.com/plastic-chain/backend/internal/domain/credential"
	"github.com/plastic-chain/backend/internal/domain/engagement"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"gorm.io/gorm"
)

// newF2RecyclingService wires a recycling service with the repositories needed
// to exercise SubmitOrder + BuildInstantFeedback (carbon account for the cycle
// count), everything else left nil (nil-safe).
func newF2RecyclingService(t *testing.T, db *gorm.DB) RecyclingService {
	t.Helper()
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	recyclingRepo := repository.NewRecyclingOrderRepository(db)
	inviteRepo := repository.NewInviteRelationRepository(db)
	inviteSvc := NewInviteService(inviteRepo, userRepo, repository.NewPointsTransactionRepository(db))
	return NewRecyclingService(recyclingRepo, userRepo, carbonRepo, nil, nil, nil, nil, inviteSvc, nil, nil, nil, nil, nil, db)
}

// TestBuildInstantFeedback_PendingAtDeposit verifies the F2 optimistic ack:
// the deposit produces a PENDING_VERIFY feedback carrying a real optimistic
// estimate + the user's attributable carbon number (never a blank spinner).
func TestBuildInstantFeedback_PendingAtDeposit(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	recyclingRepo := repository.NewRecyclingOrderRepository(db)
	inviteRepo := repository.NewInviteRelationRepository(db)
	inviteSvc := NewInviteService(inviteRepo, userRepo, repository.NewPointsTransactionRepository(db))
	svc := NewRecyclingService(recyclingRepo, userRepo, carbonRepo, nil, nil, nil, nil, inviteSvc, nil, nil, nil, nil, nil, db)

	user := &model.User{OpenID: "f2_user", Nickname: "F2", Status: "ACTIVE"}
	if err := userRepo.Create(user); err != nil {
		t.Fatalf("create user: %v", err)
	}

	order, err := svc.SubmitOrder(user.ID, model.RecyclingOrderCreateRequest{MaterialType: "PET", WeightKg: 2.0})
	if err != nil {
		t.Fatalf("SubmitOrder failed: %v", err)
	}
	if order.PendingPoints <= 0 {
		t.Fatalf("F2: expected a persisted optimistic PendingPoints estimate, got %d", order.PendingPoints)
	}

	fb, err := svc.BuildInstantFeedback(engagement.StatusPending, order, 0)
	if err != nil {
		t.Fatalf("BuildInstantFeedback pending failed: %v", err)
	}
	if fb.Event != "recycle_submitted" {
		t.Fatalf("expected event recycle_submitted, got %q", fb.Event)
	}
	if fb.Status != engagement.StatusPending {
		t.Fatalf("expected pending status, got %s", fb.Status)
	}
	if fb.EstimatePoints != order.PendingPoints {
		t.Fatalf("estimate should mirror the persisted pending points: got %d want %d", fb.EstimatePoints, order.PendingPoints)
	}
	if fb.EstimatePoints <= 0 {
		t.Fatalf("expected a positive optimistic estimate, got %d", fb.EstimatePoints)
	}
	// The pending ack must NOT advertise a confirmed number it hasn't earned.
	if fb.VerifiedPoints != 0 {
		t.Fatalf("pending ack must not carry verified_points, got %d", fb.VerifiedPoints)
	}
	if fb.PointsDelta != 0 {
		t.Fatalf("pending ack must not carry points_delta, got %d", fb.PointsDelta)
	}
}

// TestBuildInstantFeedback_VerifiedDisclosesDelta verifies the anti-
// greenwashing invariant: the calibrated verify-time ack carries the actual
// credit and discloses the delta from the optimistic estimate (never hides it).
func TestBuildInstantFeedback_VerifiedDisclosesDelta(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	recyclingRepo := repository.NewRecyclingOrderRepository(db)
	inviteRepo := repository.NewInviteRelationRepository(db)
	inviteSvc := NewInviteService(inviteRepo, userRepo, repository.NewPointsTransactionRepository(db))
	svc := NewRecyclingService(recyclingRepo, userRepo, carbonRepo, nil, nil, nil, nil, inviteSvc, nil, nil, nil, nil, nil, db)

	user := &model.User{OpenID: "f2_v", Nickname: "F2V", Status: "ACTIVE"}
	if err := userRepo.Create(user); err != nil {
		t.Fatalf("create user: %v", err)
	}
	order, err := svc.SubmitOrder(user.ID, model.RecyclingOrderCreateRequest{MaterialType: "HDPE", WeightKg: 3.0})
	if err != nil {
		t.Fatalf("SubmitOrder failed: %v", err)
	}

	// Simulate a verify-time calibration: the actual credit (120) diverges from
	// the optimistic estimate so the delta is non-zero and MUST be surfaced.
	verified := 120
	fb, err := svc.BuildInstantFeedback(engagement.StatusVerified, order, verified)
	if err != nil {
		t.Fatalf("BuildInstantFeedback verified failed: %v", err)
	}
	if fb.Event != "recycle_verified" {
		t.Fatalf("expected event recycle_verified, got %q", fb.Event)
	}
	if fb.VerifiedPoints != verified {
		t.Fatalf("expected verified_points %d, got %d", verified, fb.VerifiedPoints)
	}
	wantDelta := verified - fb.EstimatePoints
	if fb.PointsDelta != wantDelta {
		t.Fatalf("expected disclosed delta %d, got %d", wantDelta, fb.PointsDelta)
	}
}

// TestBuildInstantFeedback_NilOrderMustError guards the nil-order branch: a
// malformed caller must not get a fabricated ack.
func TestBuildInstantFeedback_NilOrderMustError(t *testing.T) {
	db := setupTestDB(t)
	svc := newF2RecyclingService(t, db)
	if _, err := svc.BuildInstantFeedback(engagement.StatusPending, nil, 0); err == nil {
		t.Fatal("expected an error for a nil order, got nil")
	}
}

// TestRecyclingService_CredentialWitnesses guards the F3 witness assembly: a
// verified order ALWAYS yields an OPERATOR witness; an AI witness is added
// only when the order actually recorded an AI confidence (no fabricated
// evidence). This is the anti-trust-collapse core of F3.
func TestRecyclingService_CredentialWitnesses(t *testing.T) {
	db := setupTestDB(t)
	svc := newF2RecyclingConcrete(t, db)

	// With AI confidence present: two independent witness kinds.
	withAI := &model.RecyclingOrder{ID: 1, MaterialType: "PET", AIConfidence: ptrFloat64(0.9)}
	ws := svc.credentialWitnesses(withAI)
	if len(ws) != 2 {
		t.Fatalf("expected 2 witnesses (operator + AI), got %d", len(ws))
	}

	// Without AI confidence: operator only — a single-witness PENDING_REVIEW,
	// which the pure credential.Evaluate will produce. We must NOT fabricate
	// an AI witness.
	noAI := &model.RecyclingOrder{ID: 2, MaterialType: "PET"}
	ws2 := svc.credentialWitnesses(noAI)
	if len(ws2) != 1 {
		t.Fatalf("operator-only order must yield exactly 1 witness (no fabricated AI), got %d", len(ws2))
	}
	if ws2[0].Kind != credential.EvidenceOperator {
		t.Fatalf("expected OPERATOR witness, got %s", ws2[0].Kind)
	}
}

// newF2RecyclingConcrete returns the concrete *recyclingService (not the
// interface) so unexported helpers like credentialWitnesses are reachable.
func newF2RecyclingConcrete(t *testing.T, db *gorm.DB) *recyclingService {
	t.Helper()
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	recyclingRepo := repository.NewRecyclingOrderRepository(db)
	inviteRepo := repository.NewInviteRelationRepository(db)
	inviteSvc := NewInviteService(inviteRepo, userRepo, repository.NewPointsTransactionRepository(db))
	credRepo := repository.NewCredentialEventRepository(db)
	return NewRecyclingService(recyclingRepo, userRepo, carbonRepo, nil, nil, nil, nil, inviteSvc, nil, nil, nil, nil, credRepo, db).(*recyclingService)
}

func ptrFloat64(v float64) *float64 { return &v }
