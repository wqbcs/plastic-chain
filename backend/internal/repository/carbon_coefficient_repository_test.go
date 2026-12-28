package repository

import (
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupCarbonCoefficientDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	// users 必须一起建：榜单查询已 JOIN users 过滤 TEST 账号（00011）。
	err = db.AutoMigrate(&model.CarbonCoefficient{}, &model.CarbonEquivalence{}, &model.CarbonAccount{}, &model.User{})
	require.NoError(t, err)
	return db
}

func TestCarbonCoefficient_GetCoefficientByMaterial(t *testing.T) {
	db := setupCarbonCoefficientDB(t)
	repo := NewCarbonRepository(db)
	coeff := &model.CarbonCoefficient{MaterialType: "PET", RecycleReductionFactor: 2.52, IsActive: true}
	db.Create(coeff)
	found, err := repo.GetCoefficientByMaterial("PET")
	require.NoError(t, err)
	require.Equal(t, "PET", found.MaterialType)
	require.InDelta(t, 2.52, found.RecycleReductionFactor, 0.01)
}

func TestCarbonCoefficient_GetCoefficientByMaterial_NotFound(t *testing.T) {
	db := setupCarbonCoefficientDB(t)
	repo := NewCarbonRepository(db)
	_, err := repo.GetCoefficientByMaterial("NONEXIST")
	require.Error(t, err)
}

func TestCarbonCoefficient_ListCoefficients(t *testing.T) {
	db := setupCarbonCoefficientDB(t)
	repo := NewCarbonRepository(db)
	db.Create(&model.CarbonCoefficient{MaterialType: "PET", IsActive: true})
	db.Create(&model.CarbonCoefficient{MaterialType: "HDPE", IsActive: true})
	// Use raw SQL to insert inactive record (GORM skips zero-value false)
	db.Exec("INSERT INTO carbon_coefficients (material_type, is_active) VALUES (?, false)", "PP")
	coeffs, err := repo.ListCoefficients()
	require.NoError(t, err)
	require.Len(t, coeffs, 2)
}

func TestCarbonCoefficient_ListWithSource(t *testing.T) {
	db := setupCarbonCoefficientDB(t)
	repo := NewCarbonRepository(db)
	db.Create(&model.CarbonCoefficient{MaterialType: "PET", Source: "TIANGONG"})
	db.Create(&model.CarbonCoefficient{MaterialType: "HDPE", Source: "IPCC"})
	coeffs, err := repo.ListWithSource()
	require.NoError(t, err)
	require.Len(t, coeffs, 2)
}

func TestCarbonCoefficient_ListMethodology(t *testing.T) {
	db := setupCarbonCoefficientDB(t)
	repo := NewCarbonRepository(db)
	db.Create(&model.CarbonCoefficient{MaterialType: "PET", IsActive: true})
	coeffs, err := repo.ListMethodology()
	require.NoError(t, err)
	require.Len(t, coeffs, 1)
}

func TestCarbonCoefficient_ListEquivalences(t *testing.T) {
	db := setupCarbonCoefficientDB(t)
	repo := NewCarbonRepository(db)
	db.Create(&model.CarbonEquivalence{Name: "1kg CO2", Unit: "kg", Factor: 1.0})
	eqs, err := repo.ListEquivalences()
	require.NoError(t, err)
	require.Len(t, eqs, 1)
	require.Equal(t, "1kg CO2", eqs[0].Name)
}

func TestCarbonCoefficient_UpsertCoefficient_New(t *testing.T) {
	db := setupCarbonCoefficientDB(t)
	repo := NewCarbonRepository(db)
	coeff := &model.CarbonCoefficient{MaterialType: "PET", RecycleReductionFactor: 2.5, IsActive: true}
	err := repo.UpsertCoefficient(coeff)
	require.NoError(t, err)
}

func TestCarbonCoefficient_UpsertCoefficient_Update(t *testing.T) {
	db := setupCarbonCoefficientDB(t)
	repo := NewCarbonRepository(db)
	coeff := &model.CarbonCoefficient{MaterialType: "PET", RecycleReductionFactor: 2.5, IsActive: true}
	db.Create(coeff)
	coeff.RecycleReductionFactor = 3.0
	err := repo.UpsertCoefficient(coeff)
	require.NoError(t, err)
	found, _ := repo.GetCoefficientByMaterial("PET")
	require.InDelta(t, 3.0, found.RecycleReductionFactor, 0.01)
}

func TestCarbonCoefficient_ImportCoefficients(t *testing.T) {
	db := setupCarbonCoefficientDB(t)
	repo := NewCarbonRepository(db)
	rows := []model.CarbonCoefficient{
		{MaterialType: "PET", RecycleReductionFactor: 2.5, IsActive: true},
		{MaterialType: "HDPE", RecycleReductionFactor: 2.0, IsActive: true},
	}
	count, err := repo.ImportCoefficients(rows)
	require.NoError(t, err)
	require.Equal(t, 2, count)
}

// seedCarbonUsers 建出 JOIN 需要的用户行（invite_code 有唯一索引，逐行不同）。
func seedCarbonUsers(t *testing.T, db *gorm.DB, ids ...uint64) {
	t.Helper()
	for _, id := range ids {
		require.NoError(t, db.Create(&model.User{
			ID:         id,
			OpenID:     "carbon-user-" + string(rune('a'+id)),
			InviteCode: "CINV" + string(rune('a'+id)),
			Nickname:   "测试用户",
			DataSource: model.DataSourceReal,
		}).Error)
	}
}

func TestCarbonCoefficient_TopUsersByCarbon(t *testing.T) {
	db := setupCarbonCoefficientDB(t)
	repo := NewCarbonRepository(db)
	seedCarbonUsers(t, db, 1, 2, 3)
	db.Create(&model.CarbonAccount{UserID: 1, TotalCarbonReductionKg: 100.0})
	db.Create(&model.CarbonAccount{UserID: 2, TotalCarbonReductionKg: 50.0})
	db.Create(&model.CarbonAccount{UserID: 3, TotalCarbonReductionKg: 200.0})
	rows, err := repo.TopUsersByCarbon(2)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	require.Equal(t, uint64(3), rows[0].UserID)
	require.InDelta(t, 200.0, rows[0].Score, 0.01)
}

func TestCarbonCoefficient_CountUsersWithCarbonAbove(t *testing.T) {
	db := setupCarbonCoefficientDB(t)
	repo := NewCarbonRepository(db)
	seedCarbonUsers(t, db, 1, 2, 3)
	db.Create(&model.CarbonAccount{UserID: 1, TotalCarbonReductionKg: 100.0})
	db.Create(&model.CarbonAccount{UserID: 2, TotalCarbonReductionKg: 50.0})
	db.Create(&model.CarbonAccount{UserID: 3, TotalCarbonReductionKg: 200.0})
	count, err := repo.CountUsersWithCarbonAbove(80.0)
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
}

// TestCarbonCoefficient_TopUsersByCarbon_ExcludesTestAccounts 钉住碳榜与积分榜同口径：
// 只排除 TEST 残留，演示用户（DEMO）保留 —— 否则演示库碳榜会空掉。
func TestCarbonCoefficient_TopUsersByCarbon_ExcludesTestAccounts(t *testing.T) {
	db := setupCarbonCoefficientDB(t)
	repo := NewCarbonRepository(db)
	require.NoError(t, db.Create(&model.User{ID: 1, OpenID: "real-1", InviteCode: "CINV1", Nickname: "真人", DataSource: model.DataSourceReal}).Error)
	require.NoError(t, db.Create(&model.User{ID: 2, OpenID: "demo:probe-1", InviteCode: "CINV2", Nickname: "测试残留", DataSource: model.DataSourceTest}).Error)
	require.NoError(t, db.Create(&model.User{ID: 3, OpenID: "demo_seed_user", InviteCode: "CINV3", Nickname: "演示用户", DataSource: model.DataSourceDemo}).Error)

	db.Create(&model.CarbonAccount{UserID: 1, TotalCarbonReductionKg: 10.0})
	db.Create(&model.CarbonAccount{UserID: 2, TotalCarbonReductionKg: 900.0})
	db.Create(&model.CarbonAccount{UserID: 3, TotalCarbonReductionKg: 30.0})

	rows, err := repo.TopUsersByCarbon(10)
	require.NoError(t, err)
	require.Len(t, rows, 2, "TEST 账号必须被排除，DEMO 与 REAL 保留")
	require.Equal(t, uint64(3), rows[0].UserID)
}
