package repository

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/plastic-chain/backend/internal/model"
)

func recoveryPointTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(&model.RecoveryPoint{}))
	return db
}

func TestRecoveryPointSeedIfEmptyWritesLanzhouDemoPoints(t *testing.T) {
	repo := NewRecoveryPointRepository(recoveryPointTestDB(t))

	require.NoError(t, repo.SeedIfEmpty())

	points, total, err := repo.AdminList(1, 50)
	require.NoError(t, err)
	require.Equal(t, int64(3), total)
	require.Len(t, points, 3)

	for _, p := range points {
		require.NotEmpty(t, p.Name)
		require.NotEmpty(t, p.Address)
		require.Equal(t, "ACTIVE", p.Status)
		require.NotZero(t, p.CapacityPerDayKg)
		// 坐标必须落在兰州七里河一带（36.0–36.1N / 103.6–103.9E）。
		// 这条断言防的是「手抖写错一位」：坐标错了不会报错，只会让距离全错。
		require.Greater(t, p.Lat, 36.0)
		require.Less(t, p.Lat, 36.1)
		require.Greater(t, p.Lng, 103.6)
		require.Less(t, p.Lng, 103.9)
	}
}

func TestRecoveryPointSeedIfEmptyIsIdempotent(t *testing.T) {
	repo := NewRecoveryPointRepository(recoveryPointTestDB(t))

	require.NoError(t, repo.SeedIfEmpty())
	require.NoError(t, repo.SeedIfEmpty())
	require.NoError(t, repo.SeedIfEmpty())

	total, err := repo.CountAll()
	require.NoError(t, err)
	require.Equal(t, int64(3), total)
}

func TestRecoveryPointSeedIfEmptyLeavesExistingDataAlone(t *testing.T) {
	db := recoveryPointTestDB(t)
	require.NoError(t, db.Create(&model.RecoveryPoint{
		Name: "真实运营点位", Address: "兰州市城关区某路 1 号",
		Lat: 36.06, Lng: 103.83, Status: "ACTIVE", CapacityPerDayKg: 50,
	}).Error)

	repo := NewRecoveryPointRepository(db)
	require.NoError(t, repo.SeedIfEmpty())

	total, err := repo.CountAll()
	require.NoError(t, err)
	// 表里已有真实点位时一条示例都不许插：演示数据绝不能污染运营库。
	require.Equal(t, int64(1), total)
}
