package repository

import (
	"testing"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupIPRepo(t *testing.T) (*gorm.DB, *IntellectualPropertyRepository) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	err = db.AutoMigrate(&model.IntellectualProperty{}, &model.IPInventor{})
	require.NoError(t, err)
	return db, NewIntellectualPropertyRepository(db)
}

func TestIntellectualProperty_CreateAndFindByID(t *testing.T) {
	_, repo := setupIPRepo(t)
	now := time.Now()
	ip := &model.IntellectualProperty{
		Title:         "一种塑料再生装置",
		Kind:          model.IPKindUtilityModel,
		Stage:         model.IPStageGranted,
		ApplicationNo: "CN20242001",
		FiledAt:       &now,
		CertificateNo: "ZL20242001",
		GrantedAt:     &now,
		Applicant:     "某某大学",
		Transferred:   false,
	}
	err := repo.Create(ip)
	require.NoError(t, err)
	require.Greater(t, ip.ID, uint64(0))

	got, err := repo.FindByID(ip.ID)
	require.NoError(t, err)
	require.Equal(t, ip.Title, got.Title)
	require.Equal(t, model.IPKindUtilityModel, got.Kind)
	require.Equal(t, model.IPStageGranted, got.Stage)
}

func TestIntellectualProperty_FindByID_NotFound(t *testing.T) {
	_, repo := setupIPRepo(t)
	_, err := repo.FindByID(999)
	require.Error(t, err)
}

func TestIntellectualProperty_Update(t *testing.T) {
	_, repo := setupIPRepo(t)
	now := time.Now()
	ip := &model.IntellectualProperty{
		Title:         "原名称",
		Kind:          model.IPKindSoftwareCopyright,
		Stage:         model.IPStageDrafting,
		ApplicationNo: "RB2024001",
		FiledAt:       &now,
		Applicant:     "测试团队",
	}
	err := repo.Create(ip)
	require.NoError(t, err)

	ip.Stage = model.IPStageAccepted
	ip.ApplicationNo = "2024SR001"
	err = repo.Update(ip)
	require.NoError(t, err)

	got, err := repo.FindByID(ip.ID)
	require.NoError(t, err)
	require.Equal(t, model.IPStageAccepted, got.Stage)
	require.Equal(t, "2024SR001", got.ApplicationNo)
}

func TestIntellectualProperty_ListAll(t *testing.T) {
	db, repo := setupIPRepo(t)
	now := time.Now()
	// Create two records
	db.Create(&model.IntellectualProperty{
		ID:    1, Title: "软著A", Kind: model.IPKindSoftwareCopyright,
		Stage: model.IPStageGranted, FiledAt: &now, Applicant: "大学A",
	})
	db.Create(&model.IntellectualProperty{
		ID:    2, Title: "专利B", Kind: model.IPKindInventionPatent,
		Stage: model.IPStageAccepted, FiledAt: &now, Applicant: "大学B",
	})
	records, err := repo.ListAll()
	require.NoError(t, err)
	require.Len(t, records, 2)
	// Ordered by filed_at ASC, id ASC
	require.Equal(t, "软著A", records[0].Title)
	require.Equal(t, "专利B", records[1].Title)
}

func TestIntellectualProperty_InventorsByIPIDs_Empty(t *testing.T) {
	_, repo := setupIPRepo(t)
	out, err := repo.InventorsByIPIDs([]uint64{})
	require.NoError(t, err)
	require.Empty(t, out)
}

func TestIntellectualProperty_InventorsByIPIDs_Success(t *testing.T) {
	db, repo := setupIPRepo(t)
	now := time.Now()
	ip := &model.IntellectualProperty{
		ID:    1, Title: "测试专利", Kind: model.IPKindInventionPatent,
		Stage: model.IPStageGranted, FiledAt: &now, Applicant: "测试",
	}
	db.Create(ip)
	db.Create(&model.IPInventor{IPID: 1, Ordinal: 1, Name: "张三", IsStudent: true})
	db.Create(&model.IPInventor{IPID: 1, Ordinal: 2, Name: "李四", IsStudent: false})
	db.Create(&model.IPInventor{IPID: 1, Ordinal: 3, Name: "王五", IsStudent: true})

	out, err := repo.InventorsByIPIDs([]uint64{1})
	require.NoError(t, err)
	require.Len(t, out[1], 3)
	require.Equal(t, 1, out[1][0].Ordinal)
	require.Equal(t, "张三", out[1][0].Name)
	require.True(t, out[1][0].IsStudent)
	require.Equal(t, "李四", out[1][1].Name)
	require.False(t, out[1][1].IsStudent)
}

func TestIntellectualProperty_InventorsByIPIDs_NotFound(t *testing.T) {
	_, repo := setupIPRepo(t)
	out, err := repo.InventorsByIPIDs([]uint64{999})
	require.NoError(t, err)
	require.Empty(t, out)
}

func TestIntellectualProperty_ReplaceInventors(t *testing.T) {
	db, repo := setupIPRepo(t)
	now := time.Now()
	ip := &model.IntellectualProperty{
		ID:    1, Title: "软著", Kind: model.IPKindSoftwareCopyright,
		Stage: model.IPStageGranted, FiledAt: &now, Applicant: "团队",
	}
	db.Create(ip)
	// Add initial inventors
	db.Create(&model.IPInventor{IPID: 1, Ordinal: 1, Name: "原第一", IsStudent: true})
	db.Create(&model.IPInventor{IPID: 1, Ordinal: 2, Name: "原第二", IsStudent: false})

	// Replace with new list
	err := repo.ReplaceInventors(1, []model.IPInventor{
		{Ordinal: 1, Name: "新第一", IsStudent: true},
		{Ordinal: 2, Name: "新第二", IsStudent: true},
		{Ordinal: 3, Name: "新第三", IsStudent: false},
	})
	require.NoError(t, err)

	// Verify old ones are gone and new ones are there
	out, err := repo.InventorsByIPIDs([]uint64{1})
	require.NoError(t, err)
	require.Len(t, out[1], 3)
	require.Equal(t, "新第一", out[1][0].Name)
	require.Equal(t, "新第二", out[1][1].Name)
	require.Equal(t, "新第三", out[1][2].Name)
}

func TestIntellectualProperty_ReplaceInventors_Empty(t *testing.T) {
	db, repo := setupIPRepo(t)
	now := time.Now()
	ip := &model.IntellectualProperty{
		ID:    1, Title: "软著", Kind: model.IPKindSoftwareCopyright,
		Stage: model.IPStageGranted, FiledAt: &now, Applicant: "团队",
	}
	db.Create(ip)
	db.Create(&model.IPInventor{IPID: 1, Ordinal: 1, Name: "原发明人", IsStudent: true})

	err := repo.ReplaceInventors(1, []model.IPInventor{})
	require.NoError(t, err)

	out, err := repo.InventorsByIPIDs([]uint64{1})
	require.NoError(t, err)
	require.Empty(t, out)
}
