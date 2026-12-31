package service

import (
	"testing"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func newTestUserService(t *testing.T, db *gorm.DB) *UserService {
	t.Helper()
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	inviteRepo := repository.NewInviteRelationRepository(db)
	inviteSvc := NewInviteService(inviteRepo, userRepo, pointsRepo)
	return NewUserService(userRepo, carbonRepo, pointsRepo, inviteSvc)
}

// TestUserList_RepoErrorPropagates pins the admin/center read failure contract:
// with a closed SQL handle the user filter and points-transaction queries must
// return the repo error, a nil slice and zero total.
func TestUserList_RepoErrorPropagates(t *testing.T) {
	db := setupTestDB(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())
	svc := newTestUserService(t, db)

	rows, total, err := svc.ListUsers(dto.ListQuery{Page: 1, PageSize: 10})
	require.Error(t, err, "expected user list error to propagate")
	require.Nil(t, rows)
	require.Zero(t, total)

	txns, totalTxn, err := svc.ListPointsTransactions(1, 1, 10, "")
	require.Error(t, err, "expected points transaction list error to propagate")
	require.Nil(t, txns)
	require.Zero(t, totalTxn)
}

func TestUserService_Register(t *testing.T) {
	db := setupTestDB(t)
	carbonRepo := repository.NewCarbonRepository(db)
	svc := newTestUserService(t, db)

	u, err := svc.Register("openid_usr_reg", "Xavier", "")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if u.ID == 0 {
		t.Fatal("expected auto-assigned user ID")
	}
	// A carbon account must be created for the new user.
	if _, err := carbonRepo.GetOrCreate(u.ID); err != nil {
		t.Fatalf("carbon account missing: %v", err)
	}
	// The 100-point registration bonus transaction must exist.
	var bonus []model.PointsTransaction
	if err := db.Where("user_id = ? AND amount = ?", u.ID, 100).Find(&bonus).Error; err != nil {
		t.Fatalf("query bonus txn: %v", err)
	}
	if len(bonus) == 0 {
		t.Error("expected the 100-point registration bonus transaction")
	}
}

func TestUserService_Register_DuplicateOpenID(t *testing.T) {
	db := setupTestDB(t)
	svc := newTestUserService(t, db)
	if _, err := svc.Register("openid_usr_dup", "Dup", ""); err != nil {
		t.Fatalf("first register: %v", err)
	}
	if _, err := svc.Register("openid_usr_dup", "Dup2", ""); err == nil {
		t.Fatal("expected error for duplicate openid, got nil")
	}
}

func TestUserService_GetMe(t *testing.T) {
	db := setupTestDB(t)
	svc := newTestUserService(t, db)
	u, _ := svc.Register("openid_usr_me", "Gema", "")
	got, err := svc.GetMe(u.ID)
	if err != nil {
		t.Fatalf("GetMe: %v", err)
	}
	if got.ID != u.ID || got.Nickname != "Gema" {
		t.Fatalf("GetMe mismatch: %+v", got)
	}
}

func TestUserService_AdjustPoints(t *testing.T) {
	db := setupTestDB(t)
	userRepo := repository.NewUserRepository(db)
	svc := newTestUserService(t, db)
	u, _ := svc.Register("openid_usr_adj", "Apa", "") // balance field stays 0 after register

	before, err := userRepo.FindByID(u.ID)
	if err != nil {
		t.Fatalf("find before: %v", err)
	}
	if err := svc.AdjustPoints(u.ID, 50, "admin adjust"); err != nil {
		t.Fatalf("AdjustPoints: %v", err)
	}
	after, _ := userRepo.FindByID(u.ID)
	if after.PointsBalance != before.PointsBalance+50 {
		t.Errorf("balance expected %d, got %d", before.PointsBalance+50, after.PointsBalance)
	}
	var adj []model.PointsTransaction
	db.Where("user_id = ? AND type = ?", u.ID, "ADJUST").Find(&adj)
	if len(adj) == 0 {
		t.Error("expected an ADJUST transaction")
	}
}

func TestUserService_CreatePointsTransaction_Success(t *testing.T) {
	db := setupTestDB(t)
	svc := newTestUserService(t, db)
	u, _ := svc.Register("openid_usr_ct", "Cti", "") // balance field stays 0

	// +30: newBalance = 0 + 30 = 30 (CreatePointsTransaction does not mutate
	// the user row's PointsBalance field; it only records BalanceAfter).
	if err := svc.CreatePointsTransaction(u.ID, 30, "EARN", "TEST", "desc", u.ID); err != nil {
		t.Fatalf("CreatePointsTransaction: %v", err)
	}
	var txn model.PointsTransaction
	if err := db.Where("user_id = ? AND amount = ?", u.ID, 30).First(&txn).Error; err != nil {
		t.Fatalf("query txn: %v", err)
	}
	if txn.BalanceAfter != 30 {
		t.Errorf("BalanceAfter expected 30, got %d", txn.BalanceAfter)
	}
}

func TestUserService_CreatePointsTransaction_InsufficientBalance(t *testing.T) {
	db := setupTestDB(t)
	svc := newTestUserService(t, db)
	u, _ := svc.Register("openid_usr_ib", "Ibi", "") // balance field 0

	err := svc.CreatePointsTransaction(u.ID, -200, "EARN", "TEST", "desc", u.ID)
	if err == nil {
		t.Fatal("expected insufficient balance error, got nil")
	}
	// No transaction should have been written.
	var txns []model.PointsTransaction
	db.Where("user_id = ? AND amount = ?", u.ID, -200).Find(&txns)
	if len(txns) != 0 {
		t.Error("no transaction should be created on insufficient balance")
	}
}
