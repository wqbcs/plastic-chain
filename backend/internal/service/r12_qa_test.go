package service_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/plastic-chain/backend/internal/ws"
	"github.com/plastic-chain/backend/pkg/errcode"
)

// nilProvider is a no-op SnapshotProvider for constructing a *ws.Hub in tests
// without starting the periodic tick.
type nilProvider struct{}

func (nilProvider) BuildPayload() ([]byte, error) { return []byte("{}"), nil }

func newTestHub() *ws.Hub {
	return ws.NewHub(nilProvider{}, 3*time.Second, "board:live")
}

// ---- shared in-memory setup (mirrors R11 contract_test.go pattern) ----

func r12Setup(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&model.User{},
		&model.CarbonAccount{},
		&model.PointsTransaction{},
		&model.RecyclingOrder{},
		&model.CarbonCoefficient{},
		&model.Notification{},
		&model.RecoveryPoint{},
		&model.SysConfig{},
	))
	return db
}

func r12SeedUser(t *testing.T, db *gorm.DB, id uint64) {
	t.Helper()
	require.NoError(t, db.Create(&model.User{
		ID: id, OpenID: fmt.Sprintf("openid_%d", id), Nickname: "u",
		PasswordHash: "x", InviteCode: fmt.Sprintf("inv_%d", id),
	}).Error)
	require.NoError(t, db.Create(&model.CarbonAccount{UserID: id, TotalCarbonReductionKg: 0}).Error)
}

func r12SeedPoint(t *testing.T, db *gorm.DB, id uint64) {
	t.Helper()
	require.NoError(t, db.Create(&model.RecoveryPoint{ID: id, Name: "p", ManagerUserID: 1, CurrentStockKg: 0}).Error)
}

// ---- T13-1: verify state machine (success / invalid / already-verified / expired) ----

func TestQAVerifyStateMachine(t *testing.T) {
	db := r12Setup(t)
	r12SeedUser(t, db, 1)
	r12SeedPoint(t, db, 10)

	recyclingRepo := repository.NewRecyclingOrderRepository(db)
	userRepo := repository.NewUserRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	recoveryRepo := repository.NewRecoveryPointRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	// notification service wired to a real (no-op hub) for Notify path
	hub := newTestHub()
	notiRepo := repository.NewNotificationRepository(db)
	notiSvc := service.NewNotificationService(notiRepo, repository.NewNotificationPreferenceRepository(db), hub)

	svc := service.NewRecyclingService(recyclingRepo, userRepo, carbonRepo, recoveryRepo, pointsRepo, notiSvc, nil, nil, nil, nil, nil, nil, nil, db)

	// pending order with valid (future) expiry
	order := &model.RecyclingOrder{
		ID:                  100,
		UserId:              1,
		RecoveryPointID:     10,
		WeightKg:            2,
		Status:              "PENDING_VERIFY",
		VerifyCode:          "VALID123",
		VerifyCodeExpiresAt: time.Now().Add(time.Hour),
		InfluencePoints:     10,
		CarbonScore:         5,
	}
	require.NoError(t, db.Create(order).Error)

	// success
	res, err := svc.VerifyOrder("VALID123", 9, 0)
	require.NoError(t, err)
	require.Equal(t, "VERIFIED", res.Order.Status)
	require.GreaterOrEqual(t, res.PointsAwarded, 10)
	// stock moved up
	var rp model.RecoveryPoint
	require.NoError(t, db.First(&rp, 10).Error)
	require.Equal(t, 2.0, rp.CurrentStockKg)
	// notification persisted to owner
	var ncnt int64
	require.NoError(t, db.Model(&model.Notification{}).Where("user_id = ?", 1).Count(&ncnt).Error)
	require.Equal(t, int64(1), ncnt)

	// already-verified (re-verify same code)
	_, err = svc.VerifyOrder("VALID123", 9, 0)
	require.ErrorIs(t, err, errcode.ErrOrderAlreadyVerified)

	// invalid code
	_, err = svc.VerifyOrder("NOPE", 9, 0)
	require.ErrorIs(t, err, errcode.ErrVerifyCodeInvalid)

	// expired code
	expOrder := &model.RecyclingOrder{
		ID:                  101,
		UserId:              1,
		RecoveryPointID:     10,
		Status:              "PENDING_VERIFY",
		VerifyCode:          "EXPIRED1",
		VerifyCodeExpiresAt: time.Now().Add(-time.Hour),
	}
	require.NoError(t, db.Create(expOrder).Error)
	_, err = svc.VerifyOrder("EXPIRED1", 9, 0)
	require.ErrorIs(t, err, errcode.ErrVerifyCodeExpired)
}

// ---- T13-2: CO-4 import Upsert + source enum normalization ----

func TestQACarbonImportUpsert(t *testing.T) {
	db := r12Setup(t)
	repo := repository.NewCarbonRepository(db)
	svc := service.NewCarbonService(repo)

	// first upsert
	require.NoError(t, svc.Upsert(&model.CarbonCoefficient{
		MaterialType: "PET", RecycleReductionFactor: 2.5, Source: "TIANGONG", StandardVersion: "v2.1",
	}))
	rows, err := svc.List()
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "TIANGONG", rows[0].Source)

	// import batch (upsert same + new), unknown source coerced to BUILTIN
	cnt, err := svc.Import([]model.CarbonCoefficient{
		{MaterialType: "PET", RecycleReductionFactor: 3.0, Source: "UNKNOWN_X"},
		{MaterialType: "HDPE", RecycleReductionFactor: 2.0, Source: "IPCC"},
	})
	require.NoError(t, err)
	require.Equal(t, 2, cnt)
	rows, _ = svc.List()
	require.Len(t, rows, 2)
	byMat := map[string]model.CarbonCoefficient{}
	for _, r := range rows {
		byMat[r.MaterialType] = r
	}
	require.Equal(t, "BUILTIN", byMat["PET"].Source)           // coerced
	require.Equal(t, 3.0, byMat["PET"].RecycleReductionFactor) // updated
	require.Equal(t, "IPCC", byMat["HDPE"].Source)
}

// ---- T13-3: notification service CRUD + read + broadcast ----

func TestQANotificationCRUD(t *testing.T) {
	db := r12Setup(t)
	r12SeedUser(t, db, 1)
	r12SeedUser(t, db, 2)
	repo := repository.NewNotificationRepository(db)
	hub := newTestHub()
	svc := service.NewNotificationService(repo, repository.NewNotificationPreferenceRepository(db), hub)

	// broadcast to all
	n, err := svc.Broadcast(nil, "contest_start", "开赛", "校园赛开始", "contest", 0)
	require.NoError(t, err)
	require.Equal(t, int64(2), n) // both users

	// list for user 1
	list, total, err := svc.ListForUser(1, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, list, 1)
	require.False(t, list[0].IsRead)

	// unread count
	uc, err := svc.UnreadCount(1)
	require.NoError(t, err)
	require.Equal(t, int64(1), uc)

	// mark read
	require.NoError(t, svc.MarkRead(list[0].ID, 1))
	uc, _ = svc.UnreadCount(1)
	require.Equal(t, int64(0), uc)

	// broadcast with specific audience
	n, _ = svc.Broadcast([]uint64{2}, "rank_changed", "排名变化", "你进前10", "rank", 0)
	require.Equal(t, int64(1), n)
	uc, _ = svc.UnreadCount(2)
	require.Equal(t, int64(2), uc) // contest + rank
}

// ---- T13-4: bigscreen frozen memoize ----

func TestQABigScreenFrozen(t *testing.T) {
	db := r12Setup(t)
	r12SeedUser(t, db, 1)
	userRepo := repository.NewUserRepository(db)
	sysRepo := repository.NewSysConfigRepository(db)
	teamRepo := repository.NewTeamRepository(db)
	leaderRepo := service.NewLeaderboardService(userRepo, repository.NewPointsTransactionRepository(db), repository.NewCarbonRepository(db))
	teamSvc := service.NewTeamService(teamRepo, userRepo, repository.NewCarbonRepository(db), repository.NewPointsTransactionRepository(db))

	svc := service.NewBigScreenService(teamSvc, leaderRepo, userRepo, sysRepo)
	// enable freeze via SysConfig
	require.NoError(t, db.Create(&model.SysConfig{ConfigKey: "leaderboard.freeze.enabled", ConfigValue: "true", Description: "freeze"}).Error)
	require.NoError(t, db.Create(&model.SysConfig{ConfigKey: "leaderboard.freeze.label", ConfigValue: "校园碳中和挑战赛", Description: "label"}).Error)

	snap1, err := svc.BuildSnapshot("all", "carbon", 10)
	require.NoError(t, err)
	require.True(t, snap1.Frozen)
	require.Equal(t, "校园碳中和挑战赛", snap1.FreezeLabel)
}
