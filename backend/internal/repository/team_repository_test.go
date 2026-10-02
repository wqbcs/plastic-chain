package repository

import (
	"testing"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupTeamDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	err = db.AutoMigrate(&model.Team{}, &model.SysConfig{}, &model.TeamMember{})
	require.NoError(t, err)
	return db
}

func TestTeam_Create(t *testing.T) {
	db := setupTeamDB(t)
	repo := NewTeamRepository(db)
	team := &model.Team{Name: "测试团队", Type: "CLASS", Status: "ACTIVE"}
	err := repo.Create(team)
	require.NoError(t, err)
	require.Greater(t, team.ID, uint64(0))
	require.NotEmpty(t, team.InviteCode)
}

func TestTeam_Update(t *testing.T) {
	db := setupTeamDB(t)
	repo := NewTeamRepository(db)
	team := &model.Team{Name: "原名称", Type: "CLASS", Status: "ACTIVE"}
	repo.Create(team)
	err := repo.Update(team.ID, map[string]interface{}{"name": "新名称"})
	require.NoError(t, err)
	found, _ := repo.FindByID(team.ID)
	require.Equal(t, "新名称", found.Name)
}

func TestTeam_FindByID(t *testing.T) {
	db := setupTeamDB(t)
	repo := NewTeamRepository(db)
	team := &model.Team{Name: "测试", Type: "CLASS", Status: "ACTIVE"}
	repo.Create(team)
	found, err := repo.FindByID(team.ID)
	require.NoError(t, err)
	require.Equal(t, team.Name, found.Name)
}

func TestTeam_FindByID_NotFound(t *testing.T) {
	db := setupTeamDB(t)
	repo := NewTeamRepository(db)
	_, err := repo.FindByID(999)
	require.Error(t, err)
	require.Equal(t, errcode.ErrNotFound, err)
}

func TestTeam_FindByInviteCode(t *testing.T) {
	db := setupTeamDB(t)
	repo := NewTeamRepository(db)
	team := &model.Team{Name: "测试", Type: "CLASS", Status: "ACTIVE"}
	repo.Create(team)
	found, err := repo.FindByInviteCode(team.InviteCode)
	require.NoError(t, err)
	require.Equal(t, team.ID, found.ID)
}

func TestTeam_GetSeason_Empty(t *testing.T) {
	db := setupTeamDB(t)
	repo := NewTeamRepository(db)
	season, err := repo.GetSeason()
	require.NoError(t, err)
	require.Nil(t, season)
}

func TestTeam_AddMember(t *testing.T) {
	db := setupTeamDB(t)
	repo := NewTeamRepository(db)
	team := &model.Team{Name: "测试", Type: "CLASS", Status: "ACTIVE"}
	repo.Create(team)
	err := repo.AddMember(team.ID, 1, "member")
	require.NoError(t, err)
	members, err := repo.ListMembers(team.ID)
	require.NoError(t, err)
	require.Len(t, members, 1)
}

func TestTeam_RemoveMember(t *testing.T) {
	db := setupTeamDB(t)
	repo := NewTeamRepository(db)
	team := &model.Team{Name: "测试", Type: "CLASS", Status: "ACTIVE"}
	repo.Create(team)
	repo.AddMember(team.ID, 1, "member")
	err := repo.RemoveMember(1)
	require.NoError(t, err)
	_, err = repo.FindMember(1)
	require.Error(t, err)
}

func TestTeam_FindMember_NotFound(t *testing.T) {
	db := setupTeamDB(t)
	repo := NewTeamRepository(db)
	_, err := repo.FindMember(999)
	require.Error(t, err)
	require.Equal(t, errcode.ErrNotFound, err)
}

func TestTeam_ListMembers(t *testing.T) {
	db := setupTeamDB(t)
	repo := NewTeamRepository(db)
	team := &model.Team{Name: "测试", Type: "CLASS", Status: "ACTIVE"}
	repo.Create(team)
	repo.AddMember(team.ID, 1, "captain")
	repo.AddMember(team.ID, 2, "member")
	members, err := repo.ListMembers(team.ID)
	require.NoError(t, err)
	require.Len(t, members, 2)
	require.Equal(t, uint64(1), members[0].UserID)
}

func TestTeam_SetCaptain(t *testing.T) {
	db := setupTeamDB(t)
	repo := NewTeamRepository(db)
	team := &model.Team{Name: "测试", Type: "CLASS", Status: "ACTIVE"}
	repo.Create(team)
	repo.AddMember(team.ID, 1, "captain")
	repo.AddMember(team.ID, 2, "member")
	err := repo.SetCaptain(team.ID, 2)
	require.NoError(t, err)
	found, _ := repo.FindByID(team.ID)
	require.Equal(t, uint64(2), found.CaptainUserID)
	members, _ := repo.ListMembers(team.ID)
	require.Len(t, members, 2)
	require.Equal(t, "captain", members[0].Role)
	require.Equal(t, "member", members[1].Role)
}

func TestTeam_CountMembers(t *testing.T) {
	db := setupTeamDB(t)
	repo := NewTeamRepository(db)
	team := &model.Team{Name: "测试", Type: "CLASS", Status: "ACTIVE"}
	repo.Create(team)
	repo.AddMember(team.ID, 1, "member")
	repo.AddMember(team.ID, 2, "member")
	repo.AddMember(team.ID, 3, "member")
	count, err := repo.CountMembers(team.ID)
	require.NoError(t, err)
	require.Equal(t, 3, count)
}

func TestTeam_ListByOrganization(t *testing.T) {
	db := setupTeamDB(t)
	repo := NewTeamRepository(db)
	orgID := uint64(10)
	team1 := &model.Team{Name: "团队A", Type: "CLASS", Status: "ACTIVE", OrganizationID: &orgID}
	team2 := &model.Team{Name: "团队B", Type: "CLASS", Status: "ACTIVE", OrganizationID: &orgID}
	repo.Create(team1)
	repo.Create(team2)
	teams, err := repo.ListByOrganization(orgID)
	require.NoError(t, err)
	require.Len(t, teams, 2)
}

func TestTeam_SetSeason(t *testing.T) {
	db := setupTeamDB(t)
	repo := NewTeamRepository(db)
	season := &model.TeamSeason{Name: "S1", Metric: "carbon"}
	err := repo.SetSeason(season)
	require.NoError(t, err)
	found, _ := repo.GetSeason()
	require.NotNil(t, found)
	require.Equal(t, "S1", found.Name)
}

func TestTeam_ListAdminFilter(t *testing.T) {
	db := setupTeamDB(t)
	repo := NewTeamRepository(db)
	repo.Create(&model.Team{Name: "Alpha Team", Type: "CLASS", Status: "ACTIVE"})
	repo.Create(&model.Team{Name: "Beta Team", Type: "CORP", Status: "ACTIVE"})
	repo.Create(&model.Team{Name: "Gamma Team", Type: "CLASS", Status: "INACTIVE"})

	q := dto.ListQuery{Keyword: "Alpha", Type: "CLASS", Status: "ACTIVE", Page: 1, PageSize: 10}
	teams, total, err := repo.ListAdminFilter(q)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, teams, 1)
	require.Equal(t, "Alpha Team", teams[0].Name)
}

func TestTeam_ListAdminFilter_Empty(t *testing.T) {
	db := setupTeamDB(t)
	repo := NewTeamRepository(db)

	q := dto.ListQuery{Keyword: "NonExistent", Page: 1, PageSize: 10}
	teams, total, err := repo.ListAdminFilter(q)
	require.NoError(t, err)
	require.Equal(t, int64(0), total)
	require.Len(t, teams, 0)
}
