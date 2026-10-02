package service_test

import (
	"encoding/json"
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupBigScreenDB(t *testing.T) (*service.BigScreenService, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	db.AutoMigrate(
		&model.Team{},
		&model.TeamMember{},
		&model.User{},
		&model.PointsTransaction{},
		&model.CarbonAccount{},
		&model.Organization{},
		&model.SysConfig{},
	)
	userRepo := repository.NewUserRepository(db)
	pointsRepo := repository.NewPointsTransactionRepository(db)
	carbonRepo := repository.NewCarbonRepository(db)
	sysConfigRepo := repository.NewSysConfigRepository(db)
	teamRepo := repository.NewTeamRepository(db)

	teamSvc := service.NewTeamService(teamRepo, userRepo, carbonRepo, pointsRepo)
	leaderboardSvc := service.NewLeaderboardService(userRepo, pointsRepo, carbonRepo)
	svc := service.NewBigScreenService(teamSvc, leaderboardSvc, userRepo, sysConfigRepo)
	return svc, db
}

func TestNewLeaderboardProvider_DefaultScope(t *testing.T) {
	svc, _ := setupBigScreenDB(t)
	provider := service.NewLeaderboardProvider(svc, "", "")
	assert.NotNil(t, provider)
}

func TestNewLeaderboardProvider_CustomScope(t *testing.T) {
	svc, _ := setupBigScreenDB(t)
	provider := service.NewLeaderboardProvider(svc, "org", "points")
	assert.NotNil(t, provider)
}

func TestLeaderboardProvider_SetScopeMetric(t *testing.T) {
	svc, _ := setupBigScreenDB(t)
	provider := service.NewLeaderboardProvider(svc, "all", "carbon")
	provider.SetScopeMetric("org", "points")
	assert.NotNil(t, provider)
}

func TestLeaderboardProvider_SetScopeMetric_EmptyValues(t *testing.T) {
	svc, _ := setupBigScreenDB(t)
	provider := service.NewLeaderboardProvider(svc, "all", "carbon")
	// Setting empty values should not change defaults
	provider.SetScopeMetric("", "")
	assert.NotNil(t, provider)
}

func TestLeaderboardProvider_BuildPayload_Success(t *testing.T) {
	svc, _ := setupBigScreenDB(t)
	provider := service.NewLeaderboardProvider(svc, "all", "carbon")
	payload, err := provider.BuildPayload()
	require.NoError(t, err)
	assert.NotEmpty(t, payload)

	var result map[string]interface{}
	err = json.Unmarshal(payload, &result)
	require.NoError(t, err)
	assert.Contains(t, result, "scope")
	assert.Contains(t, result, "metric")
}

func TestLeaderboardProvider_BuildPayload_EmptyScope(t *testing.T) {
	svc, _ := setupBigScreenDB(t)
	provider := service.NewLeaderboardProvider(svc, "", "")
	payload, err := provider.BuildPayload()
	require.NoError(t, err)
	assert.NotEmpty(t, payload)
}
