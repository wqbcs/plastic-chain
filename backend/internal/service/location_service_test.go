package service_test

import (
	"math"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/internal/service"
)

func locSetup(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.RecoveryPoint{}))
	return db
}

// haversine：同点距离≈0；约 1 度纬度 ≈ 111 km。
func TestLocationHaversine(t *testing.T) {
	svc := service.NewLocationService(nil)
	require.InDelta(t, 0.0, svc.HaversineKm(31.23, 121.47, 31.23, 121.47), 1e-6)
	// 纬度差 1 度 ≈ 111.19 km
	require.InDelta(t, 111.19, svc.HaversineKm(31.0, 121.47, 32.0, 121.47), 0.5)
}

// Nearest：按距离升序，limit 生效，距离计算正确（DB 可移植）。
func TestLocationNearestSortAndLimit(t *testing.T) {
	db := locSetup(t)
	// 三个点：原点(31.23,121.47)附近
	require.NoError(t, db.Create(&model.RecoveryPoint{ID: 1, Name: "near", Lat: 31.24, Lng: 121.47, Status: "ACTIVE"}).Error)
	require.NoError(t, db.Create(&model.RecoveryPoint{ID: 2, Name: "far", Lat: 31.30, Lng: 121.47, Status: "ACTIVE"}).Error)
	require.NoError(t, db.Create(&model.RecoveryPoint{ID: 3, Name: "mid", Lat: 31.26, Lng: 121.47, Status: "ACTIVE"}).Error)
	// 非 ACTIVE 不参与
	require.NoError(t, db.Create(&model.RecoveryPoint{ID: 4, Name: "inactive", Lat: 31.231, Lng: 121.47, Status: "INACTIVE"}).Error)

	repo := repository.NewRecoveryPointRepository(db)
	svc := service.NewLocationService(repo)

	all, err := svc.Nearest(31.23, 121.47, 0) // limit<=0 取全部
	require.NoError(t, err)
	require.Len(t, all, 3)
	// 升序：near(最近) 在前
	require.Equal(t, "near", all[0].Name)
	require.Less(t, all[0].DistanceM, all[1].DistanceM)
	require.Less(t, all[1].DistanceM, all[2].DistanceM)

	// limit=2 只返回前 2
	limited, err := svc.Nearest(31.23, 121.47, 2)
	require.NoError(t, err)
	require.Len(t, limited, 2)
	require.Equal(t, "near", limited[0].Name)
	require.Equal(t, "mid", limited[1].Name)

	// 距离量级合理（near 约 1.1km → 1100m）
	require.InDelta(t, 1110.0, all[0].DistanceM, 50.0)
}

// 避免 math 未使用告警（haversine 推导参考）。
var _ = math.Pi
