package repository

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupBatchPassportDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.BatchPassport{}))
	return db
}

func TestBatchPassport_Create(t *testing.T) {
	db := setupBatchPassportDB(t)
	repo := NewBatchPassportRepository(db)

	p := &model.BatchPassport{
		BatchNo:   "B001",
		OrgID:     1,
		ProductID: "GTIN123",
		Status:    model.PassportPending,
	}
	err := repo.Create(p)
	require.NoError(t, err)
	require.Greater(t, p.ID, uint64(0))
}

func TestBatchPassport_FindByBatchNo_Success(t *testing.T) {
	db := setupBatchPassportDB(t)
	repo := NewBatchPassportRepository(db)

	db.Create(&model.BatchPassport{BatchNo: "B001", OrgID: 1, Status: model.PassportDone})
	got, err := repo.FindByBatchNo("B001")
	require.NoError(t, err)
	require.Equal(t, "B001", got.BatchNo)
}

func TestBatchPassport_FindByBatchNo_NotFound(t *testing.T) {
	db := setupBatchPassportDB(t)
	repo := NewBatchPassportRepository(db)

	_, err := repo.FindByBatchNo("NOTEXIST")
	require.Equal(t, errcode.ErrNotFound, err)
}

func TestBatchPassport_ExistsByBatchNo(t *testing.T) {
	db := setupBatchPassportDB(t)
	repo := NewBatchPassportRepository(db)

	db.Create(&model.BatchPassport{BatchNo: "B001", OrgID: 1, Status: model.PassportPending})
	exists, err := repo.ExistsByBatchNo("B001")
	require.NoError(t, err)
	require.True(t, exists)

	exists, err = repo.ExistsByBatchNo("NOTEXIST")
	require.NoError(t, err)
	require.False(t, exists)
}

func TestBatchPassport_Update(t *testing.T) {
	db := setupBatchPassportDB(t)
	repo := NewBatchPassportRepository(db)

	db.Create(&model.BatchPassport{BatchNo: "B001", OrgID: 1, Status: model.PassportPending})
	err := repo.Update("B001", map[string]interface{}{"status": model.PassportDone})
	require.NoError(t, err)

	got, _ := repo.FindByBatchNo("B001")
	require.Equal(t, model.PassportDone, got.Status)
}

func TestBatchPassport_ListByOrg(t *testing.T) {
	db := setupBatchPassportDB(t)
	repo := NewBatchPassportRepository(db)

	db.Create(&model.BatchPassport{BatchNo: "B001", OrgID: 1, Status: model.PassportDone})
	db.Create(&model.BatchPassport{BatchNo: "B002", OrgID: 1, Status: model.PassportDone})
	db.Create(&model.BatchPassport{BatchNo: "B003", OrgID: 2, Status: model.PassportDone})

	passports, err := repo.ListByOrg(1)
	require.NoError(t, err)
	require.Len(t, passports, 2)
}

func TestBatchPassport_FindByProductID(t *testing.T) {
	db := setupBatchPassportDB(t)
	repo := NewBatchPassportRepository(db)

	db.Create(&model.BatchPassport{BatchNo: "B001", ProductID: "GTIN123", Status: model.PassportDone})
	db.Create(&model.BatchPassport{BatchNo: "B002", ProductID: "GTIN123", Status: model.PassportShipped})

	got, err := repo.FindByProductID("GTIN123")
	require.NoError(t, err)
	require.Equal(t, "B002", got.BatchNo) // Latest by ID
}

func TestBatchPassport_FindByProductID_Empty(t *testing.T) {
	db := setupBatchPassportDB(t)
	repo := NewBatchPassportRepository(db)

	_, err := repo.FindByProductID("")
	require.Equal(t, errcode.ErrNotFound, err)
}

func TestBatchPassport_SearchDonePassports(t *testing.T) {
	db := setupBatchPassportDB(t)
	repo := NewBatchPassportRepository(db)

	for i := 0; i < 5; i++ {
		db.Create(&model.BatchPassport{BatchNo: "B00" + string(rune('0'+i)), OrgID: 1, Status: model.PassportDone})
	}
	db.Create(&model.BatchPassport{BatchNo: "B00X", OrgID: 1, Status: model.PassportPending})

	passports, nextCursor, total, err := repo.SearchDonePassports(1, 0, 3)
	require.NoError(t, err)
	require.Equal(t, int64(5), total)
	require.Len(t, passports, 3)
	require.Greater(t, nextCursor, uint64(0))
}

func TestBatchPassport_CountRegistered(t *testing.T) {
	db := setupBatchPassportDB(t)
	repo := NewBatchPassportRepository(db)

	db.Create(&model.BatchPassport{BatchNo: "B001", RegistryID: "REG1", Status: model.PassportDone})
	db.Create(&model.BatchPassport{BatchNo: "B002", RegistryID: "", Status: model.PassportDone})

	count, err := repo.CountRegistered()
	require.NoError(t, err)
	require.Equal(t, int64(1), count)
}

func TestBatchPassport_RegisterInEURegistry(t *testing.T) {
	db := setupBatchPassportDB(t)
	repo := NewBatchPassportRepository(db)
	bp := &model.BatchPassport{BatchNo: "B001", Status: "DONE"}
	db.Create(bp)
	err := repo.RegisterInEURegistry(bp.BatchNo, "REG-123")
	require.NoError(t, err)
	found, _ := repo.FindByBatchNo(bp.BatchNo)
	require.Equal(t, "REG-123", found.RegistryID)
}

func TestBatchPassport_CountByStatus(t *testing.T) {
	db := setupBatchPassportDB(t)
	repo := NewBatchPassportRepository(db)
	db.Create(&model.BatchPassport{BatchNo: "B001", Status: "DONE"})
	db.Create(&model.BatchPassport{BatchNo: "B002", Status: "PENDING"})
	db.Create(&model.BatchPassport{BatchNo: "B003", Status: "DONE"})
	count, err := repo.CountByStatus("DONE")
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
}
