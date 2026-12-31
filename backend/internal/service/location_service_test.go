package service_test

import (
	"encoding/json"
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

// TestLocationListActive_RepoErrorPropagates pins the point list failure contract:
// with a closed SQL handle the active-point query must return the repo error
// with a nil slice, not an empty successful list.
func TestLocationListActive_RepoErrorPropagates(t *testing.T) {
	db := locSetup(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())
	svc := service.NewLocationService(repository.NewRecoveryPointRepository(db))

	rows, err := svc.ListActive(10)
	require.Error(t, err, "expected point list error to propagate")
	require.Nil(t, rows)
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
	require.NotNil(t, all[0].DistanceM)
	require.NotNil(t, all[1].DistanceM)
	require.NotNil(t, all[2].DistanceM)
	require.Less(t, *all[0].DistanceM, *all[1].DistanceM)
	require.Less(t, *all[1].DistanceM, *all[2].DistanceM)

	// limit=2 只返回前 2
	limited, err := svc.Nearest(31.23, 121.47, 2)
	require.NoError(t, err)
	require.Len(t, limited, 2)
	require.Equal(t, "near", limited[0].Name)
	require.Equal(t, "mid", limited[1].Name)

	// 距离量级合理（near 约 1.1km → 1100m）
	require.InDelta(t, 1110.0, *all[0].DistanceM, 50.0)
}

// 避免 math 未使用告警（haversine 推导参考）。
var _ = math.Pi

// —— 兰工坪 / 彭家坪 / 兰州西站：用真实 GCJ-02 坐标交叉校验距离 ——
//
// 这三条坐标来自高德千舆「地址→坐标」的实测返回，不是编的。用它断言 haversine
// 的意义：公式写错一位不会报错，只会让全站距离一起错，而距离正是这个页面唯一
// 的信息量。
var (
	gongpingGate = model.RecoveryPoint{
		Name: "兰工坪校区东门回收点", Lat: 36.054778, Lng: 103.777496,
		Status: "ACTIVE", CapacityPerDayKg: 120,
	}
	pengjiapingGate = model.RecoveryPoint{
		Name: "彭家坪校区东门回收点", Lat: 36.056462, Lng: 103.742257,
		Status: "ACTIVE", CapacityPerDayKg: 100,
	}
	westStation = model.RecoveryPoint{
		Name: "兰州西站回收点", Lat: 36.068819, Lng: 103.752106,
		Status: "ACTIVE", CapacityPerDayKg: 80,
	}
)

func TestLocationHaversineKnownLanzhouPair(t *testing.T) {
	svc := service.NewLocationService(nil)
	km := svc.HaversineKm(gongpingGate.Lat, gongpingGate.Lng, pengjiapingGate.Lat, pengjiapingGate.Lng)
	// 两个东门实测相距约 3.2km（东西向 ~3.17km + 南北向 ~0.19km）。
	require.Greater(t, km, 3.0)
	require.Less(t, km, 3.4)
}

func TestLocationNearestLanzhouOrdering(t *testing.T) {
	db := locSetup(t)
	require.NoError(t, db.Create(&[]model.RecoveryPoint{westStation, pengjiapingGate, gongpingGate}).Error)
	svc := service.NewLocationService(repository.NewRecoveryPointRepository(db))

	got, err := svc.Nearest(gongpingGate.Lat, gongpingGate.Lng, 10)
	require.NoError(t, err)
	require.Len(t, got, 3)
	require.Equal(t, "兰工坪校区东门回收点", got[0].Name)
	require.Equal(t, "兰州西站回收点", got[1].Name)
	require.Equal(t, "彭家坪校区东门回收点", got[2].Name)
	require.InDelta(t, 0.0, *got[0].DistanceM, 1.0)
}

// 无坐标路径：distance_m 必须是 null，不能是 0。
// 0 会被前端格式化成「0 m」并排到第一位，等于告诉用户「就在你脚下」。
func TestLocationListActiveHasNoDistance(t *testing.T) {
	db := locSetup(t)
	require.NoError(t, db.Create(&[]model.RecoveryPoint{gongpingGate, westStation}).Error)
	svc := service.NewLocationService(repository.NewRecoveryPointRepository(db))

	got, err := svc.ListActive(10)
	require.NoError(t, err)
	require.Len(t, got, 2)
	for _, p := range got {
		require.Nil(t, p.DistanceM)
	}

	raw, err := json.Marshal(got)
	require.NoError(t, err)
	var decoded []map[string]any
	require.NoError(t, json.Unmarshal(raw, &decoded))
	for _, m := range decoded {
		v, ok := m["distance_m"]
		require.True(t, ok, "distance_m 键必须始终出现，前端靠它区分有无距离")
		require.Nil(t, v)
	}
}

func TestLocationListActiveHonoursLimit(t *testing.T) {
	db := locSetup(t)
	require.NoError(t, db.Create(&[]model.RecoveryPoint{westStation, pengjiapingGate, gongpingGate}).Error)
	svc := service.NewLocationService(repository.NewRecoveryPointRepository(db))

	got, err := svc.ListActive(2)
	require.NoError(t, err)
	require.Len(t, got, 2)
}
