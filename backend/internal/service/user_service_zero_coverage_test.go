package service

import (
	"testing"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/stretchr/testify/require"
)

func TestUserService_GetCarbonAccount(t *testing.T) {
	db := setupTestDB(t)
	svc := newTestUserService(t, db)
	u, _ := svc.Register("openid_gca", "Gca", "")
	acct, err := svc.GetCarbonAccount(u.ID)
	require.NoError(t, err)
	require.NotNil(t, acct)
	require.Equal(t, u.ID, acct.UserID)
}

func TestUserService_ListUsers(t *testing.T) {
	db := setupTestDB(t)
	svc := newTestUserService(t, db)
	// Register a few users
	for i := 0; i < 3; i++ {
		svc.Register("openid_list"+string(rune('a'+i)), "User"+string(rune('a'+i)), "")
	}
	list, total, err := svc.ListUsers(dto.ListQuery{Page: 1, PageSize: 10})
	require.NoError(t, err)
	require.GreaterOrEqual(t, total, int64(3))
	require.Len(t, list, 3)
}

func TestUserService_UpdateMe(t *testing.T) {
	db := setupTestDB(t)
	svc := newTestUserService(t, db)
	u, _ := svc.Register("openid_um", "Ume", "")
	err := svc.UpdateMe(u.ID, map[string]string{"nickname": "UpdatedName"})
	require.NoError(t, err)
	got, _ := svc.GetMe(u.ID)
	require.Equal(t, "UpdatedName", got.Nickname)
}

func TestUserService_UpdateMe_EmptyChanges(t *testing.T) {
	db := setupTestDB(t)
	svc := newTestUserService(t, db)
	u, _ := svc.Register("openid_ume", "Ume2", "")
	err := svc.UpdateMe(u.ID, map[string]string{})
	require.NoError(t, err) // no-op is fine
}

func TestUserService_MarkOnboarded(t *testing.T) {
	db := setupTestDB(t)
	svc := newTestUserService(t, db)
	u, _ := svc.Register("openid_mo", "Moe", "")
	err := svc.MarkOnboarded(u.ID)
	require.NoError(t, err)
	got, _ := svc.GetMe(u.ID)
	require.True(t, got.Onboarded)
}

func TestUserService_MarkOnboarded_Idempotent(t *testing.T) {
	db := setupTestDB(t)
	svc := newTestUserService(t, db)
	u, _ := svc.Register("openid_moi", "Moi", "")
	require.NoError(t, svc.MarkOnboarded(u.ID))
	require.NoError(t, svc.MarkOnboarded(u.ID)) // second call is no-op
	got, _ := svc.GetMe(u.ID)
	require.True(t, got.Onboarded)
}

func TestUserService_ListPointsTransactions(t *testing.T) {
	db := setupTestDB(t)
	svc := newTestUserService(t, db)
	u, _ := svc.Register("openid_lpt", "Lpt", "")
	// Create a few transactions
	svc.CreatePointsTransaction(u.ID, 50, "EARN", "TEST", "test txn", u.ID)
	svc.CreatePointsTransaction(u.ID, 30, "SPEND", "TEST", "spend txn", u.ID)

	txnList, total, err := svc.ListPointsTransactions(u.ID, 1, 10, "")
	require.NoError(t, err)
	require.GreaterOrEqual(t, total, int64(2)) // registration bonus + 2 txns
	require.Len(t, txnList, int(total))
}

func TestUserService_ListPointsTransactions_WithSourceType(t *testing.T) {
	db := setupTestDB(t)
	svc := newTestUserService(t, db)
	u, _ := svc.Register("openid_lpts", "Lpts", "")
	// Create an EARN transaction with a specific sourceType
	svc.CreatePointsTransaction(u.ID, 50, "EARN", "RECYCLE", "earn txn", u.ID)
	svc.CreatePointsTransaction(u.ID, 30, "SPEND", "EXCHANGE", "spend txn", u.ID)

	// sourceType filters by source_type column (RECYCLE, EXCHANGE, etc.)
	txnList, total, err := svc.ListPointsTransactions(u.ID, 1, 10, "RECYCLE")
	require.NoError(t, err)
	require.GreaterOrEqual(t, total, int64(1))
	require.Len(t, txnList, 1)
	require.Equal(t, "RECYCLE", txnList[0].SourceType)
}
