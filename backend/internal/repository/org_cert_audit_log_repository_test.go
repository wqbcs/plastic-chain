package repository

import (
	"testing"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupOrgCertAuditLogRepo(t *testing.T) (*gorm.DB, *OrgCertAuditLogRepository) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	err = db.AutoMigrate(&model.OrgCertAuditLog{})
	require.NoError(t, err)
	return db, NewOrgCertAuditLogRepository(db)
}

func TestOrgCertAuditLog_Create(t *testing.T) {
	_, repo := setupOrgCertAuditLogRepo(t)
	log := &model.OrgCertAuditLog{
		OrgID:      1,
		OperatorID: 10,
		Action:     model.OrgCertActionMark,
		BeforeJSON: `{"certified":false}`,
		AfterJSON:  `{"certified":true}`,
	}
	err := repo.Create(log)
	require.NoError(t, err)
	require.Greater(t, log.ID, uint64(0))
	require.False(t, log.CreatedAt.IsZero())
}

func TestOrgCertAuditLog_Create_UsesProvidedCreatedAt(t *testing.T) {
	_, repo := setupOrgCertAuditLogRepo(t)
	fixedTime := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	log := &model.OrgCertAuditLog{
		OrgID:      1,
		OperatorID: 10,
		Action:     model.OrgCertActionRevoke,
		BeforeJSON: `{"certified":true}`,
		AfterJSON:  `{"certified":false}`,
		CreatedAt:  fixedTime,
	}
	err := repo.Create(log)
	require.NoError(t, err)
	require.Equal(t, fixedTime.Unix(), log.CreatedAt.Unix())
}

func TestOrgCertAuditLog_ListByOrg(t *testing.T) {
	db, repo := setupOrgCertAuditLogRepo(t)
	// Create logs for org 1 and org 2
	db.Create(&model.OrgCertAuditLog{OrgID: 1, OperatorID: 10, Action: model.OrgCertActionMark, BeforeJSON: `{"certified":false}`, AfterJSON: `{"certified":true}`})
	db.Create(&model.OrgCertAuditLog{OrgID: 1, OperatorID: 10, Action: model.OrgCertActionUpdate, BeforeJSON: `{"cert_type":"ISO"}`, AfterJSON: `{"cert_type":"ISO9001"}`})
	db.Create(&model.OrgCertAuditLog{OrgID: 2, OperatorID: 10, Action: model.OrgCertActionMark, BeforeJSON: `{"certified":false}`, AfterJSON: `{"certified":true}`})

	logs, err := repo.ListByOrg(1)
	require.NoError(t, err)
	require.Len(t, logs, 2)
	require.Equal(t, model.OrgCertActionMark, logs[0].Action)
	require.Equal(t, model.OrgCertActionUpdate, logs[1].Action)
}

func TestOrgCertAuditLog_ListByOrg_Empty(t *testing.T) {
	_, repo := setupOrgCertAuditLogRepo(t)
	logs, err := repo.ListByOrg(999)
	require.NoError(t, err)
	require.Empty(t, logs)
}

func TestOrgCertAuditLog_FindByID(t *testing.T) {
	db, repo := setupOrgCertAuditLogRepo(t)
	log := &model.OrgCertAuditLog{OrgID: 1, OperatorID: 10, Action: model.OrgCertActionMark, BeforeJSON: `{}`, AfterJSON: `{}`}
	db.Create(log)

	got, err := repo.FindByID(log.ID)
	require.NoError(t, err)
	require.Equal(t, log.OrgID, got.OrgID)
	require.Equal(t, model.OrgCertActionMark, got.Action)
}

func TestOrgCertAuditLog_FindByID_NotFound(t *testing.T) {
	_, repo := setupOrgCertAuditLogRepo(t)
	_, err := repo.FindByID(999)
	require.Error(t, err)
	require.Equal(t, errcode.ErrNotFound, err)
}
