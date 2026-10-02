package repository

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupOrganizationDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Organization{}))
	return db
}

func TestOrganization_Create(t *testing.T) {
	db := setupOrganizationDB(t)
	repo := NewOrganizationRepository(db)

	org := &model.Organization{Name: "Test Org", Type: "SCHOOL", Status: "ACTIVE"}
	err := repo.Create(org)
	require.NoError(t, err)
	require.Greater(t, org.ID, uint64(0))
	require.False(t, org.CreatedAt.IsZero())
}

func TestOrganization_FindByID_Success(t *testing.T) {
	db := setupOrganizationDB(t)
	repo := NewOrganizationRepository(db)

	db.Create(&model.Organization{Name: "Org A", Type: "SCHOOL", Status: "ACTIVE"})
	got, err := repo.FindByID(1)
	require.NoError(t, err)
	require.Equal(t, "Org A", got.Name)
}

func TestOrganization_FindByID_NotFound(t *testing.T) {
	db := setupOrganizationDB(t)
	repo := NewOrganizationRepository(db)

	_, err := repo.FindByID(99999)
	require.Equal(t, errcode.ErrOrgNotFound, err)
}

func TestOrganization_Update(t *testing.T) {
	db := setupOrganizationDB(t)
	repo := NewOrganizationRepository(db)

	db.Create(&model.Organization{Name: "Original", Type: "SCHOOL", Status: "ACTIVE"})
	err := repo.Update(1, map[string]interface{}{"name": "Updated"})
	require.NoError(t, err)

	got, _ := repo.FindByID(1)
	require.Equal(t, "Updated", got.Name)
}

func TestOrganization_ListActive(t *testing.T) {
	db := setupOrganizationDB(t)
	repo := NewOrganizationRepository(db)

	db.Create(&model.Organization{Name: "A", Type: "SCHOOL", Status: "ACTIVE"})
	db.Create(&model.Organization{Name: "B", Type: "ENTERPRISE", Status: "ACTIVE"})
	db.Create(&model.Organization{Name: "C", Type: "SCHOOL", Status: "INACTIVE"})

	orgs, err := repo.ListActive()
	require.NoError(t, err)
	require.Len(t, orgs, 2)
	require.Equal(t, "A", orgs[0].Name)
	require.Equal(t, "B", orgs[1].Name)
}

func TestOrganization_ListByIDs(t *testing.T) {
	db := setupOrganizationDB(t)
	repo := NewOrganizationRepository(db)

	db.Create(&model.Organization{Name: "A", Type: "SCHOOL", Status: "ACTIVE"})
	db.Create(&model.Organization{Name: "B", Type: "SCHOOL", Status: "ACTIVE"})
	db.Create(&model.Organization{Name: "C", Type: "SCHOOL", Status: "ACTIVE"})

	orgs, err := repo.ListByIDs([]uint64{1, 3})
	require.NoError(t, err)
	require.Len(t, orgs, 2)
}

func TestOrganization_ListByIDs_Empty(t *testing.T) {
	db := setupOrganizationDB(t)
	repo := NewOrganizationRepository(db)

	orgs, err := repo.ListByIDs([]uint64{})
	require.NoError(t, err)
	require.Nil(t, orgs)
}

func TestOrganization_ListAdminFilter(t *testing.T) {
	db := setupOrganizationDB(t)
	repo := NewOrganizationRepository(db)

	db.Create(&model.Organization{Name: "School A", Type: "SCHOOL", Status: "ACTIVE"})
	db.Create(&model.Organization{Name: "School B", Type: "SCHOOL", Status: "ACTIVE"})
	db.Create(&model.Organization{Name: "Company X", Type: "ENTERPRISE", Status: "ACTIVE"})

	orgs, total, err := repo.ListAdminFilter(dto.ListQuery{Keyword: "School", Page: 1, PageSize: 10})
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Len(t, orgs, 2)
}
