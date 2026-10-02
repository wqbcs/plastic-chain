package repository

import (
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupBaseDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.AuditLog{}))
	return db
}

func TestBaseRepository_FindByID_Success(t *testing.T) {
	db := setupBaseDB(t)
	base := NewBaseRepository(db)
	log := &model.AuditLog{ActorType: "admin", ActorID: 1, Action: "create", Resource: "user", ResourceID: 1}
	require.NoError(t, base.Create(log))

	var found model.AuditLog
	err := base.FindByID(log.ID, &found)
	require.NoError(t, err)
	require.Equal(t, log.ID, found.ID)
}

func TestBaseRepository_FindByID_NotFound(t *testing.T) {
	db := setupBaseDB(t)
	base := NewBaseRepository(db)

	var found model.AuditLog
	err := base.FindByID(99999, &found)
	require.Error(t, err)
}

func TestBaseRepository_List(t *testing.T) {
	db := setupBaseDB(t)
	base := NewBaseRepository(db)
	db.Create(&model.AuditLog{ActorType: "admin", ActorID: 1, Action: "create", Resource: "user", ResourceID: 1})
	db.Create(&model.AuditLog{ActorType: "admin", ActorID: 2, Action: "update", Resource: "order", ResourceID: 2})

	var logs []model.AuditLog
	err := base.List(1, 10, &logs)
	require.NoError(t, err)
	require.Len(t, logs, 2)
}

func TestBaseRepository_Count(t *testing.T) {
	db := setupBaseDB(t)
	base := NewBaseRepository(db)
	db.Create(&model.AuditLog{ActorType: "admin", ActorID: 1, Action: "create", Resource: "user", ResourceID: 1})
	db.Create(&model.AuditLog{ActorType: "admin", ActorID: 2, Action: "create", Resource: "user", ResourceID: 2})

	count, err := base.Count(&model.AuditLog{}, nil)
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
}

func TestBaseRepository_Update(t *testing.T) {
	db := setupBaseDB(t)
	base := NewBaseRepository(db)
	log := &model.AuditLog{ActorType: "admin", ActorID: 1, Action: "create", Resource: "user", ResourceID: 1}
	base.Create(log)

	err := base.Update(log, map[string]interface{}{"action": "update"})
	require.NoError(t, err)

	var found model.AuditLog
	base.FindByID(log.ID, &found)
	require.Equal(t, "update", found.Action)
}

func TestBaseRepository_Delete(t *testing.T) {
	db := setupBaseDB(t)
	base := NewBaseRepository(db)
	log := &model.AuditLog{ActorType: "admin", ActorID: 1, Action: "create", Resource: "user", ResourceID: 1}
	base.Create(log)

	err := base.Delete(&model.AuditLog{}, log.ID)
	require.NoError(t, err)

	var count int64
	db.Model(&model.AuditLog{}).Where("id = ?", log.ID).Count(&count)
	require.Equal(t, int64(0), count)
}

func TestBaseRepository_Transaction(t *testing.T) {
	db := setupBaseDB(t)
	base := NewBaseRepository(db)

	err := base.Transaction(func(tx *gorm.DB) error {
		log := &model.AuditLog{ActorType: "admin", ActorID: 1, Action: "create", Resource: "user", ResourceID: 1}
		if err := tx.Create(log).Error; err != nil {
			return err
		}
		return nil
	})
	require.NoError(t, err)

	var count int64
	db.Model(&model.AuditLog{}).Count(&count)
	require.Equal(t, int64(1), count)
}

func TestBaseRepository_SoftDelete(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.ShareToken{}))

	base := NewBaseRepository(db)

	// Create a share token with gorm.Model (has DeletedAt)
	token := &model.ShareToken{
		Token:    "softdel123",
		UserID:   1,
		Scope:    "carbon:user:1",
		TTLSeconds: 86400,
	}
	require.NoError(t, base.Create(token))
	require.Greater(t, token.ID, uint(0))

	// Soft delete should mark deleted_at
	err = base.SoftDelete(&model.ShareToken{}, token.ID)
	require.NoError(t, err)

	// Verify it's deleted
	var count int64
	db.Model(&model.ShareToken{}).Where("id = ?", token.ID).Count(&count)
	require.Equal(t, int64(0), count)
}
