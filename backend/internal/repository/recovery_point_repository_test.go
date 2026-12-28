package repository

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupRecoveryPointDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.RecoveryPoint{}))
	return db
}

func TestRecoveryPoint_ListActive(t *testing.T) {
	db := setupRecoveryPointDB(t)
	repo := NewRecoveryPointRepository(db)

	db.Create(&model.RecoveryPoint{Name: "A", Status: "ACTIVE", ManagerUserID: 1})
	db.Create(&model.RecoveryPoint{Name: "B", Status: "INACTIVE", ManagerUserID: 1})
	db.Create(&model.RecoveryPoint{Name: "C", Status: "ACTIVE", ManagerUserID: 2})

	points, err := repo.ListActive()
	require.NoError(t, err)
	require.Len(t, points, 2)
	require.Equal(t, "A", points[0].Name)
	require.Equal(t, "C", points[1].Name)
}

// 演示点位不进面向用户的列表，也不占「活跃回收点」这个对外披露的座数。
// 背景：实拍时 C 端排行榜上出现「[演示] 校园东门回收点 22.7 kg」，
// 它与真实网点并排出现，用户没有任何理由怀疑它是假的。
func TestRecoveryPoint_DemoPointsHiddenFromUserFacingLists(t *testing.T) {
	db := setupRecoveryPointDB(t)
	repo := NewRecoveryPointRepository(db)

	require.NoError(t, db.Create(&model.RecoveryPoint{Name: "真实A", Status: "ACTIVE"}).Error)
	require.NoError(t, db.Create(&model.RecoveryPoint{Name: "[演示] B", Status: "ACTIVE", DataSource: model.DataSourceDemo}).Error)
	// 空来源按 REAL：迁移前的老点位必须继续可见
	require.NoError(t, db.Create(&model.RecoveryPoint{Name: "存量C", Status: "ACTIVE"}).Error)

	active, err := repo.ListActive()
	require.NoError(t, err)
	names := make([]string, 0, len(active))
	for _, p := range active {
		names = append(names, p.Name)
	}
	require.ElementsMatch(t, []string{"真实A", "存量C"}, names)

	paged, total, err := repo.ListActivePaged(1, 10)
	require.NoError(t, err)
	require.EqualValues(t, 2, total, "分页 total 必须与列表口径一致")
	require.Len(t, paged, 2)

	count, err := repo.CountActive()
	require.NoError(t, err)
	require.EqualValues(t, 2, count)

	// 后台仍要能看到演示点位（要能改它、停用它）
	adminRows, adminTotal, err := repo.AdminList(1, 10)
	require.NoError(t, err)
	require.EqualValues(t, 3, adminTotal)
	require.Len(t, adminRows, 3)
}
func TestRecoveryPoint_FindByID_Success(t *testing.T) {
	db := setupRecoveryPointDB(t)
	repo := NewRecoveryPointRepository(db)

	db.Create(&model.RecoveryPoint{Name: "Point1", Status: "ACTIVE"})
	got, err := repo.FindByID(1)
	require.NoError(t, err)
	require.Equal(t, "Point1", got.Name)
}

func TestRecoveryPoint_FindByID_NotFound(t *testing.T) {
	db := setupRecoveryPointDB(t)
	repo := NewRecoveryPointRepository(db)

	_, err := repo.FindByID(99999)
	require.Equal(t, errcode.ErrNotFound, err)
}

func TestRecoveryPoint_ExistsByID(t *testing.T) {
	db := setupRecoveryPointDB(t)
	repo := NewRecoveryPointRepository(db)

	db.Create(&model.RecoveryPoint{Name: "P1", Status: "ACTIVE"})
	exists, err := repo.ExistsByID(1)
	require.NoError(t, err)
	require.True(t, exists)

	exists, err = repo.ExistsByID(99999)
	require.NoError(t, err)
	require.False(t, exists)
}

func TestRecoveryPoint_ExistsByID_Zero(t *testing.T) {
	db := setupRecoveryPointDB(t)
	repo := NewRecoveryPointRepository(db)

	exists, err := repo.ExistsByID(0)
	require.NoError(t, err)
	require.False(t, exists)
}

func TestRecoveryPoint_ListByManagerUserID(t *testing.T) {
	db := setupRecoveryPointDB(t)
	repo := NewRecoveryPointRepository(db)

	db.Create(&model.RecoveryPoint{Name: "P1", Status: "ACTIVE", ManagerUserID: 1})
	db.Create(&model.RecoveryPoint{Name: "P2", Status: "ACTIVE", ManagerUserID: 1})
	db.Create(&model.RecoveryPoint{Name: "P3", Status: "ACTIVE", ManagerUserID: 2})

	points, err := repo.ListByManagerUserID(1)
	require.NoError(t, err)
	require.Len(t, points, 2)
}

func TestRecoveryPoint_ListByManagerUserID_Zero(t *testing.T) {
	db := setupRecoveryPointDB(t)
	repo := NewRecoveryPointRepository(db)

	points, err := repo.ListByManagerUserID(0)
	require.NoError(t, err)
	require.Nil(t, points)
}

func TestRecoveryPoint_FindByContactPhone(t *testing.T) {
	// Note: RecoveryPoint model does not have ContactPhone field - testing FindByManagerUserID instead
	db := setupRecoveryPointDB(t)
	repo := NewRecoveryPointRepository(db)

	db.Create(&model.RecoveryPoint{Name: "P1", ManagerUserID: 1})
	got, err := repo.FindByManagerUserID(1)
	require.NoError(t, err)
	require.Equal(t, "P1", got.Name)
}

func TestRecoveryPoint_UpdateStockKg(t *testing.T) {
	db := setupRecoveryPointDB(t)
	repo := NewRecoveryPointRepository(db)

	db.Create(&model.RecoveryPoint{Name: "P1", CurrentStockKg: 10.0})
	err := repo.UpdateStockKg(1, 25.5)
	require.NoError(t, err)

	got, _ := repo.FindByID(1)
	require.Equal(t, 25.5, got.CurrentStockKg)
}

func TestRecoveryPoint_AdjustStockKg_Increase(t *testing.T) {
	db := setupRecoveryPointDB(t)
	repo := NewRecoveryPointRepository(db)

	db.Create(&model.RecoveryPoint{Name: "P1", CurrentStockKg: 10.0})
	err := repo.AdjustStockKg(1, 5.0)
	require.NoError(t, err)

	got, _ := repo.FindByID(1)
	require.Equal(t, 15.0, got.CurrentStockKg)
}

func TestRecoveryPoint_AdjustStockKg_Decrease(t *testing.T) {
	db := setupRecoveryPointDB(t)
	repo := NewRecoveryPointRepository(db)

	db.Create(&model.RecoveryPoint{Name: "P1", CurrentStockKg: 10.0})
	err := repo.AdjustStockKg(1, -3.0)
	require.NoError(t, err)

	got, _ := repo.FindByID(1)
	require.Equal(t, 7.0, got.CurrentStockKg)
}

func TestRecoveryPoint_AdjustStockKg_NegativeFloor(t *testing.T) {
	db := setupRecoveryPointDB(t)
	repo := NewRecoveryPointRepository(db)

	db.Create(&model.RecoveryPoint{Name: "P1", CurrentStockKg: 5.0})
	err := repo.AdjustStockKg(1, -10.0)
	require.NoError(t, err)

	got, _ := repo.FindByID(1)
	require.Equal(t, 0.0, got.CurrentStockKg)
}

func TestRecoveryPoint_AdjustStockKg_NotFound(t *testing.T) {
	db := setupRecoveryPointDB(t)
	repo := NewRecoveryPointRepository(db)

	err := repo.AdjustStockKg(99999, 5.0)
	require.Equal(t, errcode.ErrNotFound, err)
}

func TestRecoveryPoint_FindByManagerUserID(t *testing.T) {
	db := setupRecoveryPointDB(t)
	repo := NewRecoveryPointRepository(db)

	db.Create(&model.RecoveryPoint{Name: "P1", ManagerUserID: 1})
	db.Create(&model.RecoveryPoint{Name: "P2", ManagerUserID: 1})

	got, err := repo.FindByManagerUserID(1)
	require.NoError(t, err)
	require.Equal(t, "P1", got.Name)
}

func TestRecoveryPoint_FindByManagerUserID_NotFound(t *testing.T) {
	db := setupRecoveryPointDB(t)
	repo := NewRecoveryPointRepository(db)

	_, err := repo.FindByManagerUserID(99999)
	require.Equal(t, errcode.ErrNotFound, err)
}

func TestRecoveryPoint_AdminList(t *testing.T) {
	db := setupRecoveryPointDB(t)
	repo := NewRecoveryPointRepository(db)

	for i := 0; i < 5; i++ {
		db.Create(&model.RecoveryPoint{Name: "P" + string(rune('1'+i)), Status: "ACTIVE"})
	}

	points, total, err := repo.AdminList(1, 3)
	require.NoError(t, err)
	require.Equal(t, int64(5), total)
	require.Len(t, points, 3)
}

func TestRecoveryPoint_CountActive(t *testing.T) {
	db := setupRecoveryPointDB(t)
	repo := NewRecoveryPointRepository(db)

	db.Create(&model.RecoveryPoint{Name: "P1", Status: "ACTIVE"})
	db.Create(&model.RecoveryPoint{Name: "P2", Status: "ACTIVE"})
	db.Create(&model.RecoveryPoint{Name: "P3", Status: "INACTIVE"})

	count, err := repo.CountActive()
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
}

func TestRecoveryPoint_CountAll(t *testing.T) {
	db := setupRecoveryPointDB(t)
	repo := NewRecoveryPointRepository(db)

	db.Create(&model.RecoveryPoint{Name: "P1", Status: "ACTIVE"})
	db.Create(&model.RecoveryPoint{Name: "P2", Status: "INACTIVE"})

	count, err := repo.CountAll()
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
}
