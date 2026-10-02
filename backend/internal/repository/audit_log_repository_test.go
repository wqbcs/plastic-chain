package repository

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAuditLogDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.AuditLog{}))
	return db
}

func TestAuditLog_Create(t *testing.T) {
	db := setupAuditLogDB(t)
	repo := NewAuditLogRepository(db)

	log := &model.AuditLog{
		ActorType: "admin",
		ActorID:   1,
		Action:    "CREATE",
		Resource:  "organization",
	}
	require.NoError(t, repo.Create(log))
	require.NotZero(t, log.ID)
	require.NotZero(t, log.CreatedAt)
}

func TestAuditLog_ListByFilter(t *testing.T) {
	db := setupAuditLogDB(t)
	repo := NewAuditLogRepository(db)

	repo.Create(&model.AuditLog{ActorType: "admin", Action: "CREATE", Resource: "org1"})
	repo.Create(&model.AuditLog{ActorType: "admin", Action: "UPDATE", Resource: "org1"})
	repo.Create(&model.AuditLog{ActorType: "user", Action: "CREATE", Resource: "org2"})

	logs, total, err := repo.ListByFilter("admin", "CREATE", "", time.Time{}, time.Now(), 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, logs, 1)
	require.Equal(t, "org1", logs[0].Resource)
}

func TestAuditLog_ActivityByActors(t *testing.T) {
	db := setupAuditLogDB(t)
	repo := NewAuditLogRepository(db)

	now := time.Now()
	repo.Create(&model.AuditLog{ActorType: "admin", ActorID: 1, Action: "CREATE", Resource: "r1", CreatedAt: now})
	repo.Create(&model.AuditLog{ActorType: "admin", ActorID: 2, Action: "UPDATE", Resource: "r2", CreatedAt: now})

	activities, err := repo.ActivityByActors([]uint64{1, 2}, now.Add(-time.Hour), now.Add(time.Hour))
	require.NoError(t, err)
	require.Len(t, activities, 2)
}
