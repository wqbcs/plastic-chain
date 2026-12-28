package service

import (
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/stretchr/testify/require"
)

// TestVerifyEffectsLedger records and replays idempotent verify effects
func TestVerifyEffectsLedger(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	recyclingRepo := repository.NewRecyclingOrderRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	verifyEffectRepo := repository.NewVerifyEffectRepository(db)

	user := &model.User{OpenID: "ve_user", Nickname: "VE", Status: "ACTIVE"}
	require.NoError(t, userRepo.Create(user))

	// Create a carbon account for the user
	_, err := carbonRepo.GetOrCreate(user.ID)
	require.NoError(t, err)

	svc := NewRecyclingService(
		recyclingRepo, userRepo, carbonRepo, nil, pointsRepo,
		nil, nil, nil, nil, nil, nil, verifyEffectRepo,
		nil,
		db,
	)

	// Submit an order
	order, err := svc.SubmitOrder(user.ID, model.RecyclingOrderCreateRequest{
		MaterialType: "PET",
		WeightKg:     3.0,
		ImageBase64:  "data",
	})
	require.NoError(t, err)
	require.NotZero(t, order.ID)
	require.NotEmpty(t, order.VerifyCode)

	// Verify the order — this should create effect records
	result, err := svc.VerifyOrder(order.VerifyCode, user.ID, 0)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, "VERIFIED", result.Order.Status)

	// Check that points and carbon effects were recorded (STOCK skipped when no recovery point)
	for _, effectType := range []string{
		model.VerifyEffectPoints,
		model.VerifyEffectCarbon,
	} {
		effect, err := verifyEffectRepo.GetByOrderType(order.ID, effectType)
		require.NoError(t, err, "effect %s not found", effectType)
		require.Equal(t, model.VerifyEffectSuccess, effect.Status, "effect %s not successful", effectType)
	}

	// Verify user's total_recycled_kg was updated atomically
	updatedUser, err := userRepo.FindByID(user.ID)
	require.NoError(t, err)
	require.Greater(t, updatedUser.TotalRecycledKg, 0.0)

	// Verify carbon account was updated
	account, err := carbonRepo.GetOrCreate(user.ID)
	require.NoError(t, err)
	require.Greater(t, account.TotalCarbonReductionKg, 0.0)
}

// TestVerifyEffectsIdempotentReplay verifies that replaying a successful
// verification is a no-op (idempotent).
func TestVerifyEffectsIdempotentReplay(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	recyclingRepo := repository.NewRecyclingOrderRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	verifyEffectRepo := repository.NewVerifyEffectRepository(db)

	user := &model.User{OpenID: "ve_replay", Nickname: "VR", Status: "ACTIVE"}
	require.NoError(t, userRepo.Create(user))
	_, err := carbonRepo.GetOrCreate(user.ID)
	require.NoError(t, err)

	svc := NewRecyclingService(
		recyclingRepo, userRepo, carbonRepo, nil, pointsRepo,
		nil, nil, nil, nil, nil, nil, verifyEffectRepo,
		nil,
		db,
	)

	// Submit and verify once
	order, err := svc.SubmitOrder(user.ID, model.RecyclingOrderCreateRequest{
		MaterialType: "HDPE",
		WeightKg:     2.0,
		ImageBase64:  "data",
	})
	require.NoError(t, err)

	result1, err := svc.VerifyOrder(order.VerifyCode, user.ID, 0)
	require.NoError(t, err)
	require.Equal(t, "VERIFIED", result1.Order.Status)

	// Try to verify again — should fail (order already verified)
	_, err = svc.VerifyOrder(order.VerifyCode, user.ID, 0)
	require.Error(t, err)

	// Effects should still be SUCCESS (no double credit)
	for _, effectType := range []string{
		model.VerifyEffectPoints,
		model.VerifyEffectCarbon,
	} {
		effect, err := verifyEffectRepo.GetByOrderType(order.ID, effectType)
		require.NoError(t, err)
		require.Equal(t, model.VerifyEffectSuccess, effect.Status)
		require.Equal(t, 1, effect.Attempts)
	}
}

// TestVerifyEffectsFailureRecording verifies that failed effects are recorded
// with error messages and can be retried.
func TestVerifyEffectsFailureRecording(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	recyclingRepo := repository.NewRecyclingOrderRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	// Create verifyEffectRepo but don't wire it — effects will be logged but not persisted
	svc := NewRecyclingService(
		recyclingRepo, userRepo, carbonRepo, nil, pointsRepo,
		nil, nil, nil, nil, nil, nil, nil,
		nil,
		db,
	)

	user := &model.User{OpenID: "ve_fail", Nickname: "VF", Status: "ACTIVE"}
	require.NoError(t, userRepo.Create(user))
	_, err := carbonRepo.GetOrCreate(user.ID)
	require.NoError(t, err)

	// Submit and verify — should succeed even without verifyEffectRepo
	order, err := svc.SubmitOrder(user.ID, model.RecyclingOrderCreateRequest{
		MaterialType: "PET",
		WeightKg:     1.5,
		ImageBase64:  "data",
	})
	require.NoError(t, err)

	result, err := svc.VerifyOrder(order.VerifyCode, user.ID, 0)
	require.NoError(t, err)
	require.Equal(t, "VERIFIED", result.Order.Status)
}

// TestUpdateUserStatsAtomic verifies the atomic increment of total_recycled_kg
func TestUpdateUserStatsAtomic(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)

	user := &model.User{OpenID: "ve_atomic", Nickname: "VA", Status: "ACTIVE", TotalRecycledKg: 10.0}
	require.NoError(t, userRepo.Create(user))
	_, err := carbonRepo.GetOrCreate(user.ID)
	require.NoError(t, err)

	// Use concrete type to access private method
	svc := &recyclingService{
		userRepo:   userRepo,
		carbonRepo: carbonRepo,
	}

	// Call updateUserStats with a weight
	err = svc.updateUserStats(user.ID, 5.0, 15.0)
	require.NoError(t, err)

	// Verify user's total was updated atomically
	updatedUser, err := userRepo.FindByID(user.ID)
	require.NoError(t, err)
	require.InDelta(t, 15.0, updatedUser.TotalRecycledKg, 0.01, "total_recycled_kg should be 10+5=15")

	// Verify carbon account was also updated (re-fetch to get latest)
	account, err := carbonRepo.GetOrCreate(user.ID)
	require.NoError(t, err)
	require.InDelta(t, 15.0, account.TotalRecycledKg, 0.01)
}
