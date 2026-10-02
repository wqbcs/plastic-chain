package repository

import (
	"errors"
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupProjectMemberDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	err = db.AutoMigrate(&model.ProjectMember{})
	require.NoError(t, err)
	return db
}

func TestProjectMember_Create(t *testing.T) {
	db := setupProjectMemberDB(t)
	repo := NewProjectMemberRepository(db)
	m := &model.ProjectMember{
		Name:        "张三",
		College:     "计算机学院",
		Major:       "计算机科学",
		Grade:       "2022级",
		ProjectRole: "TECH",
		IsAdvisor:   false,
		Status:      "ACTIVE",
	}
	err := repo.Create(m)
	require.NoError(t, err)
	require.Greater(t, m.ID, uint64(0))
}

func TestProjectMember_Create_ZeroValueBool(t *testing.T) {
	db := setupProjectMemberDB(t)
	repo := NewProjectMemberRepository(db)
	m := &model.ProjectMember{
		Name:        "李四",
		ProjectRole: "RESEARCH",
		IsAdvisor:   false,
		Status:      "ACTIVE",
	}
	err := repo.Create(m)
	require.NoError(t, err)
	require.Greater(t, m.ID, uint64(0))
	require.False(t, m.IsAdvisor)
}

func TestProjectMember_FindByID_NotFound(t *testing.T) {
	db := setupProjectMemberDB(t)
	repo := NewProjectMemberRepository(db)
	_, err := repo.FindByID(999)
	require.Error(t, err)
	// FindByID returns gorm.ErrRecordNotFound, not errcode.ErrNotFound
	require.True(t, errors.Is(err, gorm.ErrRecordNotFound))
}

func TestProjectMember_FindByID_Found(t *testing.T) {
	db := setupProjectMemberDB(t)
	repo := NewProjectMemberRepository(db)
	m := &model.ProjectMember{Name: "王五", ProjectRole: "DESIGN", IsAdvisor: false, Status: "ACTIVE"}
	err := repo.Create(m)
	require.NoError(t, err)
	found, err := repo.FindByID(m.ID)
	require.NoError(t, err)
	require.Equal(t, m.Name, found.Name)
}

func TestProjectMember_Update(t *testing.T) {
	db := setupProjectMemberDB(t)
	repo := NewProjectMemberRepository(db)
	m := &model.ProjectMember{Name: "赵六", ProjectRole: "BIZ", IsAdvisor: false, Status: "ACTIVE"}
	err := repo.Create(m)
	require.NoError(t, err)
	m.ProjectRole = "OPERATION"
	err = repo.Update(m)
	require.NoError(t, err)
	found, _ := repo.FindByID(m.ID)
	require.Equal(t, "OPERATION", found.ProjectRole)
}

func TestProjectMember_ListActive(t *testing.T) {
	db := setupProjectMemberDB(t)
	repo := NewProjectMemberRepository(db)
	m1 := &model.ProjectMember{Name: "A", ProjectRole: "TECH", IsAdvisor: false, Status: "ACTIVE"}
	m2 := &model.ProjectMember{Name: "B", ProjectRole: "DESIGN", IsAdvisor: false, Status: "INACTIVE"}
	_ = repo.Create(m1)
	_ = repo.Create(m2)
	list, err := repo.ListActive()
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, "A", list[0].Name)
}

func TestProjectMember_ListByIDs(t *testing.T) {
	db := setupProjectMemberDB(t)
	repo := NewProjectMemberRepository(db)
	m1 := &model.ProjectMember{Name: "X", Status: "ACTIVE"}
	m2 := &model.ProjectMember{Name: "Y", Status: "ACTIVE"}
	_ = repo.Create(m1)
	_ = repo.Create(m2)
	m, err := repo.ListByIDs([]uint64{m1.ID, m2.ID})
	require.NoError(t, err)
	require.Len(t, m, 2)
	require.Equal(t, "X", m[m1.ID].Name)
	require.Equal(t, "Y", m[m2.ID].Name)
}

func TestProjectMember_ListByIDs_Empty(t *testing.T) {
	db := setupProjectMemberDB(t)
	repo := NewProjectMemberRepository(db)
	m, err := repo.ListByIDs([]uint64{})
	require.NoError(t, err)
	require.Len(t, m, 0)
}

func TestProjectMember_ListActive_AdvisorSortedLast(t *testing.T) {
	db := setupProjectMemberDB(t)
	repo := NewProjectMemberRepository(db)
	s1 := &model.ProjectMember{Name: "Student1", ProjectRole: "TECH", IsAdvisor: false, Status: "ACTIVE"}
	s2 := &model.ProjectMember{Name: "Student2", ProjectRole: "DESIGN", IsAdvisor: false, Status: "ACTIVE"}
	a1 := &model.ProjectMember{Name: "Advisor", ProjectRole: "ADVISOR", IsAdvisor: true, Status: "ACTIVE"}
	_ = repo.Create(s1)
	_ = repo.Create(s2)
	_ = repo.Create(a1)
	list, err := repo.ListActive()
	require.NoError(t, err)
	require.Len(t, list, 3)
	require.False(t, list[0].IsAdvisor)
	require.False(t, list[1].IsAdvisor)
	require.True(t, list[2].IsAdvisor)
}

var _ = errcode.ErrNotFound // avoid unused import warning
