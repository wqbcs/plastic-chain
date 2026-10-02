package repository

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
)

func contestSetup(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Organization{}, &model.ContestTemplate{}, &model.ContestTemplateOrg{}))
	return db
}

func TestContestTemplateCRUD(t *testing.T) {
	db := contestSetup(t)
	repo := NewContestTemplateRepository(db)

	tpl := &model.ContestTemplate{
		Name:         "校园减碳挑战",
		Scene:        "CAMPUS_CARBON",
		Metric:       "carbon",
		SeasonStart:  time.Now(),
		SeasonEnd:    time.Now().Add(24 * time.Hour),
		RewardPoints: 100,
		Status:       "DRAFT",
	}
	require.NoError(t, repo.Create(tpl))
	require.NotZero(t, tpl.ID)

	got, err := repo.FindByID(tpl.ID)
	require.NoError(t, err)
	require.Equal(t, "校园减碳挑战", got.Name)

	require.NoError(t, repo.Update(tpl.ID, map[string]interface{}{"status": "ACTIVE"}))
	got, _ = repo.FindByID(tpl.ID)
	require.Equal(t, "ACTIVE", got.Status)

	_, err = repo.FindByID(99999)
	require.ErrorIs(t, err, errcode.ErrContestNotFound)
}

func TestContestTemplateListActive(t *testing.T) {
	db := contestSetup(t)
	repo := NewContestTemplateRepository(db)
	require.NoError(t, db.Create(&model.ContestTemplate{Name: "A", Scene: "CAMPUS_CARBON", Status: "ACTIVE"}).Error)
	require.NoError(t, db.Create(&model.ContestTemplate{Name: "B", Scene: "CAMPUS_CARBON", Status: "DRAFT"}).Error)
	rows, err := repo.ListActive()
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "A", rows[0].Name)
}

func TestContestTemplateListAdminFilter(t *testing.T) {
	db := contestSetup(t)
	repo := NewContestTemplateRepository(db)
	require.NoError(t, db.Create(&model.ContestTemplate{Name: "校园赛", Scene: "CAMPUS_CARBON", Status: "ACTIVE"}).Error)
	require.NoError(t, db.Create(&model.ContestTemplate{Name: "企业赛", Scene: "ENTERPRISE_ESG", Status: "ACTIVE"}).Error)

	rows, total, err := repo.ListAdminFilter(dto.ListQuery{Keyword: "校园", Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Equal(t, "校园赛", rows[0].Name)
}

func TestContestTemplateBindOrgs(t *testing.T) {
	db := contestSetup(t)
	repo := NewContestTemplateRepository(db)
	require.NoError(t, db.Create(&model.Organization{Name: "O1", Type: "SCHOOL"}).Error)
	require.NoError(t, db.Create(&model.Organization{Name: "O2", Type: "SCHOOL"}).Error)
	require.NoError(t, db.Create(&model.ContestTemplate{Name: "T", Scene: "CAMPUS_CARBON", Status: "ACTIVE"}).Error)

	// 绑定 [1,2]
	require.NoError(t, repo.BindOrgs(1, []uint64{1, 2}))
	ids, err := repo.ListOrgs(1)
	require.NoError(t, err)
	require.ElementsMatch(t, []uint64{1, 2}, ids)

	// 全量替换 → [2]
	require.NoError(t, repo.BindOrgs(1, []uint64{2}))
	ids, err = repo.ListOrgs(1)
	require.NoError(t, err)
	require.Equal(t, []uint64{2}, ids)
}

func TestContestTemplateListOrgs_Empty(t *testing.T) {
	db := contestSetup(t)
	repo := NewContestTemplateRepository(db)
	require.NoError(t, db.Create(&model.ContestTemplate{Name: "T", Scene: "CAMPUS_CARBON", Status: "ACTIVE"}).Error)
	ids, err := repo.ListOrgs(1)
	require.NoError(t, err)
	require.Empty(t, ids)
}

func TestContestTemplate_CreateTimestamps(t *testing.T) {
	db := contestSetup(t)
	repo := NewContestTemplateRepository(db)

	before := time.Now()
	tpl := &model.ContestTemplate{Name: "TS", Scene: "CAMPUS_CARBON", Status: "DRAFT"}
	require.NoError(t, repo.Create(tpl))
	after := time.Now()

	require.True(t, !tpl.CreatedAt.IsZero())
	require.True(t, tpl.CreatedAt.After(before) || tpl.CreatedAt.Equal(before))
	require.True(t, tpl.CreatedAt.Before(after) || tpl.CreatedAt.Equal(after))
	require.True(t, !tpl.UpdatedAt.IsZero())
	require.Equal(t, tpl.CreatedAt, tpl.UpdatedAt)
}

func TestContestTemplate_ListAdminFilter_Keyword(t *testing.T) {
	db := contestSetup(t)
	repo := NewContestTemplateRepository(db)
	require.NoError(t, db.Create(&model.ContestTemplate{Name: "校园减碳", Scene: "CAMPUS_CARBON", Status: "ACTIVE"}).Error)
	require.NoError(t, db.Create(&model.ContestTemplate{Name: "企业ESG", Scene: "ENTERPRISE_ESG", Status: "ACTIVE"}).Error)

	rows, total, err := repo.ListAdminFilter(dto.ListQuery{Keyword: "碳", Page: 1, PageSize: 10})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Equal(t, "校园减碳", rows[0].Name)
}

func TestContestTemplate_ListAdminFilter_Status(t *testing.T) {
	db := contestSetup(t)
	repo := NewContestTemplateRepository(db)
	require.NoError(t, db.Create(&model.ContestTemplate{Name: "D1", Scene: "CAMPUS_CARBON", Status: "DRAFT"}).Error)
	require.NoError(t, db.Create(&model.ContestTemplate{Name: "A1", Scene: "CAMPUS_CARBON", Status: "ACTIVE"}).Error)

	rows, total, err := repo.ListAdminFilter(dto.ListQuery{Status: "DRAFT", Page: 1, PageSize: 10})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Equal(t, "D1", rows[0].Name)
}
