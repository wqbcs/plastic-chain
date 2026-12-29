package service

import (
	"errors"
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func newRecyclingServiceForTests(t *testing.T) (*recyclingService, *gorm.DB) {
	t.Helper()
	db := setupTestDB(t)
	recyclingRepo := repository.NewRecyclingOrderRepository(db)
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	recoveryRepo := repository.NewRecoveryPointRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	verifyEffectRepo := repository.NewVerifyEffectRepository(db)
	svc := NewRecyclingService(
		recyclingRepo, userRepo, carbonRepo, recoveryRepo,
		pointsRepo, nil, nil, nil, nil, nil, nil, verifyEffectRepo, nil, db,
	).(*recyclingService)
	return svc, db
}

func TestRecyclingRecognize_EmptyImage(t *testing.T) {
	svc, _ := newRecyclingServiceForTests(t)
	_, _, err := svc.Recognize(1, "")
	require.Error(t, err)
	require.Contains(t, err.Error(), "empty image")
}

func TestRecyclingRecognize_NoAIClient(t *testing.T) {
	svc, _ := newRecyclingServiceForTests(t)
	// aiClient is nil -> should return ErrAIService
	_, _, err := svc.Recognize(1, "data:image/png;base64,abc")
	require.Error(t, err)
	require.True(t, errors.Is(err, errcode.ErrAIService))
}

func TestRecyclingGetOrderByCode(t *testing.T) {
	svc, db := newRecyclingServiceForTests(t)
	user := &model.User{OpenID: "goc_user", Nickname: "GOC", Status: "ACTIVE"}
	require.NoError(t, db.Create(user).Error)
	order, err := svc.SubmitOrder(user.ID, model.RecyclingOrderCreateRequest{
		MaterialType: "PET", WeightKg: 1.0, ImageBase64: "img",
	})
	require.NoError(t, err)
	got, err := svc.GetOrderByCode(order.VerifyCode)
	require.NoError(t, err)
	require.Equal(t, order.ID, got.ID)
}

func TestRecyclingGetOrderByCode_NotFound(t *testing.T) {
	svc, _ := newRecyclingServiceForTests(t)
	_, err := svc.GetOrderByCode("NONEXIST")
	require.Error(t, err)
}

func TestRecyclingGetCarbonAccount(t *testing.T) {
	svc, db := newRecyclingServiceForTests(t)
	user := &model.User{OpenID: "gc_user", Nickname: "GC", Status: "ACTIVE"}
	require.NoError(t, db.Create(user).Error)
	acct, err := svc.GetCarbonAccount(user.ID)
	require.NoError(t, err)
	require.NotNil(t, acct)
	require.Equal(t, user.ID, acct.UserID)
}

func TestRecyclingSubmitReturn_Success(t *testing.T) {
	svc, db := newRecyclingServiceForTests(t)
	user := &model.User{OpenID: "sr_user", Nickname: "SR", Status: "ACTIVE"}
	require.NoError(t, db.Create(user).Error)
	order, err := svc.SubmitOrder(user.ID, model.RecyclingOrderCreateRequest{
		MaterialType: "PET", WeightKg: 1.0, ImageBase64: "img",
	})
	require.NoError(t, err)
	require.NoError(t, svc.SubmitReturn(user.ID, order.ID))
	updated, _ := svc.GetOrderByCode(order.VerifyCode)
	require.Equal(t, "RETURNED", updated.Status)
}

func TestRecyclingSubmitReturn_WrongUser(t *testing.T) {
	svc, db := newRecyclingServiceForTests(t)
	u1 := &model.User{OpenID: "sr_u1", Nickname: "U1", InviteCode: "SRU1INV", Status: "ACTIVE"}
	u2 := &model.User{OpenID: "sr_u2", Nickname: "U2", InviteCode: "SRU2INV", Status: "ACTIVE"}
	require.NoError(t, db.Create(u1).Error)
	require.NoError(t, db.Create(u2).Error)
	order, _ := svc.SubmitOrder(u1.ID, model.RecyclingOrderCreateRequest{
		MaterialType: "PET", WeightKg: 1.0, ImageBase64: "img",
	})
	err := svc.SubmitReturn(u2.ID, order.ID)
	require.Error(t, err)
	require.True(t, errors.Is(err, errcode.ErrInvalidCredentials))
}

func TestRecyclingIncrementStockKg(t *testing.T) {
	svc, db := newRecyclingServiceForTests(t)
	point := &model.RecoveryPoint{Name: "RP1", Lat: 1.0, Lng: 1.0, CapacityPerDayKg: 100}
	require.NoError(t, db.Create(point).Error)
	require.NoError(t, svc.IncrementStockKg(point.ID, 5.0))
	updated, _ := svc.recoveryRepo.FindByID(point.ID)
	require.NotNil(t, updated)
	require.Greater(t, updated.CurrentStockKg, 0.0)
}

func TestRecyclingCountPending(t *testing.T) {
	svc, db := newRecyclingServiceForTests(t)
	user := &model.User{OpenID: "cp_user", Nickname: "CP", Status: "ACTIVE"}
	require.NoError(t, db.Create(user).Error)
	_, err := svc.SubmitOrder(user.ID, model.RecyclingOrderCreateRequest{
		MaterialType: "PET", WeightKg: 1.0, ImageBase64: "img",
	})
	require.NoError(t, err)
	count, err := svc.CountPending()
	require.NoError(t, err)
	require.Greater(t, count, int64(0))
}

func TestRecyclingListByStatus(t *testing.T) {
	svc, db := newRecyclingServiceForTests(t)
	user := &model.User{OpenID: "lbs_user", Nickname: "LBS", Status: "ACTIVE"}
	require.NoError(t, db.Create(user).Error)
	_, err := svc.SubmitOrder(user.ID, model.RecyclingOrderCreateRequest{
		MaterialType: "PET", WeightKg: 1.0, ImageBase64: "img",
	})
	require.NoError(t, err)
	list, total, err := svc.ListByStatus("PENDING_VERIFY", 1, 10)
	require.NoError(t, err)
	require.Greater(t, total, int64(0))
	require.Len(t, list, int(total))
}

func TestRecyclingRejectOrder(t *testing.T) {
	svc, db := newRecyclingServiceForTests(t)
	user := &model.User{OpenID: "ro_user", Nickname: "RO", Status: "ACTIVE"}
	require.NoError(t, db.Create(user).Error)
	order, err := svc.SubmitOrder(user.ID, model.RecyclingOrderCreateRequest{
		MaterialType: "PET", WeightKg: 1.0, ImageBase64: "img",
	})
	require.NoError(t, err)
	require.NoError(t, svc.RejectOrder(order.VerifyCode, "contaminated", "MATERIAL_MISMATCH"))
	got, _ := svc.GetOrderByCode(order.VerifyCode)
	require.Equal(t, "REJECTED", got.Status)
	require.Equal(t, "MATERIAL_MISMATCH", got.RejectReasonCode)
}

func TestRecyclingRejectOrder_NotFound(t *testing.T) {
	svc, _ := newRecyclingServiceForTests(t)
	err := svc.RejectOrder("NOPE", "reason", "")
	require.Error(t, err)
	require.True(t, errors.Is(err, errcode.ErrVerifyCodeInvalid))
}

func TestRecyclingReportIssue(t *testing.T) {
	svc, db := newRecyclingServiceForTests(t)
	point := &model.RecoveryPoint{Name: "RI1", Lat: 1.0, Lng: 1.0, CapacityPerDayKg: 100}
	require.NoError(t, db.Create(point).Error)
	// notificationSvc is nil -> should degrade gracefully
	err := svc.ReportIssue(point.ID, 1, "leaking")
	require.NoError(t, err)
}

func TestRecyclingReportIssue_InvalidPoint(t *testing.T) {
	svc, _ := newRecyclingServiceForTests(t)
	err := svc.ReportIssue(99999, 1, "nonexistent")
	require.Error(t, err)
	require.True(t, errors.Is(err, errcode.ErrInvalidParam))
}

func TestRecyclingPreviewOrder(t *testing.T) {
	svc, _ := newRecyclingServiceForTests(t)
	points, carbonKg, factorValue, factorUnit, factorVersion, formula, rule, rejects := svc.PreviewOrder("PET", 2.5)
	require.Greater(t, points, 0.0)
	require.Greater(t, carbonKg, 0.0)
	require.Greater(t, factorValue, 0.0)
	require.NotEmpty(t, factorUnit)
	require.NotEmpty(t, factorVersion)
	require.NotEmpty(t, formula)
	require.NotEmpty(t, rule)
	require.Len(t, rejects, 0)
}

func TestRecyclingPreviewOrder_WeightTooLarge(t *testing.T) {
	svc, _ := newRecyclingServiceForTests(t)
	_, _, _, _, _, _, rule, rejects := svc.PreviewOrder("PET", 1500)
	require.Contains(t, rule, "人工复核")
	require.Len(t, rejects, 2)
}

func TestRecyclingPreviewOrder_WeightTooSmall(t *testing.T) {
	svc, _ := newRecyclingServiceForTests(t)
	_, _, _, _, _, _, rule, _ := svc.PreviewOrder("PET", 0.05)
	require.Contains(t, rule, "过轻")
}

func TestRecyclingPreviewOrder_EmptyMaterial(t *testing.T) {
	svc, _ := newRecyclingServiceForTests(t)
	_, _, _, _, _, _, _, rejects := svc.PreviewOrder("", 1.0)
	require.Len(t, rejects, 1)
	require.Contains(t, rejects[0], "材质")
}
