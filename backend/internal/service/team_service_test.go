package service

import (
	"errors"
	"testing"
	"time"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// TestListAdminTeams_RepoErrorPropagates pins the admin list failure contract:
// with a closed SQL handle the team filter query fails and ListAdminTeams must
// return the error with a nil slice and zero total, not an empty successful board.
func TestListAdminTeams_RepoErrorPropagates(t *testing.T) {
	db, svc := newTeamServiceDB(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	rows, total, err := svc.ListAdminTeams(dto.ListQuery{Page: 1, PageSize: 10})
	require.Error(t, err, "expected repo query error to propagate")
	require.Nil(t, rows)
	require.Zero(t, total)
}

func newTeamServiceDB(t *testing.T) (*gorm.DB, TeamService) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	// Keep a single connection so the in-memory DB is shared across all
	// operations (sqlite :memory: is per-connection otherwise).
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	if err := db.AutoMigrate(
		&model.User{},
		&model.Team{},
		&model.TeamMember{},
		&model.CarbonAccount{},
		&model.RecyclingOrder{},
		&model.PointsTransaction{},
		&model.SysConfig{},
		&model.TeamGoalRecord{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	repo := repository.NewTeamRepository(db)
	svc := NewTeamService(repo, repository.NewUserRepository(db), repository.NewCarbonRepository(db), repository.NewPointsTransactionRepository(db))
	return db, svc
}

func TestTierOf(t *testing.T) {
	db, svc := newTeamServiceDB(t)
	_ = db
	// Total = 0 -> all D.
	assert.Equal(t, "D", svc.TierOf(1, 0))

	// total=100: S<=5, A<=20, B<=50, C<=80, else D.
	assert.Equal(t, "S", svc.TierOf(1, 100)) // ceil(5) = 5
	assert.Equal(t, "S", svc.TierOf(5, 100)) // boundary rank 5
	assert.Equal(t, "A", svc.TierOf(6, 100)) // ceil(20)=20
	assert.Equal(t, "A", svc.TierOf(20, 100))
	assert.Equal(t, "B", svc.TierOf(21, 100)) // ceil(50)=50
	assert.Equal(t, "B", svc.TierOf(50, 100))
	assert.Equal(t, "C", svc.TierOf(51, 100)) // ceil(80)=80
	assert.Equal(t, "C", svc.TierOf(80, 100))
	assert.Equal(t, "D", svc.TierOf(81, 100))
	assert.Equal(t, "D", svc.TierOf(100, 100))

	// total=1: S<=ceil(0.05)=1 -> rank 1 is S.
	assert.Equal(t, "S", svc.TierOf(1, 1))
	// total=3: S<=1, A<=1, B<=2, C<=3 -> rank1 S, rank2 B, rank3 C.
	assert.Equal(t, "S", svc.TierOf(1, 3))
	assert.Equal(t, "B", svc.TierOf(2, 3))
	assert.Equal(t, "C", svc.TierOf(3, 3))
}

func TestResolveWindow(t *testing.T) {
	db, svc := newTeamServiceDB(t)
	// resolveWindow is unexported; reach the concrete implementation to test it.
	ts, ok := svc.(*teamService)
	require.True(t, ok, "svc must be *teamService")

	// all -> zero window.
	s, e, err := ts.resolveWindow("all")
	require.NoError(t, err)
	assert.True(t, s.IsZero() && e.IsZero(), "all scope = zero window")

	// week -> Monday 00:00 .. now.
	s, e, err = ts.resolveWindow("week")
	require.NoError(t, err)
	assert.Equal(t, time.Monday, s.Weekday(), "week starts on Monday")
	assert.Equal(t, 0, s.Hour()+s.Minute()+s.Second(), "week starts at 00:00")
	assert.False(t, e.IsZero(), "week end = now")

	// month -> first of month 00:00 .. now.
	s, e, err = ts.resolveWindow("month")
	require.NoError(t, err)
	assert.Equal(t, 1, s.Day(), "month starts on the 1st")
	assert.Equal(t, 0, s.Hour()+s.Minute()+s.Second())
	assert.False(t, e.IsZero())

	// season: unset -> degrades to zero window (all).
	s, e, err = ts.resolveWindow("season")
	require.NoError(t, err)
	assert.True(t, s.IsZero() && e.IsZero(), "unset season degrades to all (zero window)")

	// season: configured -> returns stored window (use the SAME db the service
	// reads from, so the SysConfig row is visible to resolveWindow).
	repo := repository.NewTeamRepository(db)
	start := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2024, 6, 30, 23, 59, 59, 0, time.UTC)
	require.NoError(t, repo.SetSeason(&model.TeamSeason{Name: "S1", StartAt: start, EndAt: end, Metric: "carbon"}))
	s, e, err = ts.resolveWindow("season")
	require.NoError(t, err)
	assert.Equal(t, start, s)
	assert.Equal(t, end, e)
}

func TestGetTeamLeaderboardCache(t *testing.T) {
	db, svc := newTeamServiceDB(t)

	// Team with a single member whose carbon account = 100.
	team := &model.Team{Name: "CacheTeam", Type: "FREE", Status: "ACTIVE", InviteCode: "CACHE-TINV"}
	require.NoError(t, db.Create(team).Error)
	u := &model.User{OpenID: "cache-u", Nickname: "CU", InviteCode: "CACHEINV", Status: "ACTIVE"}
	require.NoError(t, db.Create(u).Error)
	require.NoError(t, db.Create(&model.TeamMember{TeamID: team.ID, UserID: u.ID, Role: "captain"}).Error)
	require.NoError(t, db.Create(&model.CarbonAccount{UserID: u.ID, TotalCarbonReductionKg: 100}).Error)

	score := func() float64 {
		entries, err := svc.GetTeamLeaderboard("all", "carbon", 1000, false)
		require.NoError(t, err)
		for _, e := range entries {
			if e.TeamID == team.ID {
				return e.TotalCarbonReductionKg
			}
		}
		return -1
	}

	assert.Equal(t, 100.0, score(), "initial score")

	// Mutate the carbon account directly; without force the cache must be hit.
	require.NoError(t, db.Model(&model.CarbonAccount{}).Where("user_id = ?", u.ID).Update("total_carbon_reduction_kg", 200).Error)
	assert.Equal(t, 100.0, score(), "cache hit returns stale 100")

	// force=true must recompute and reflect the new 200.
	entries, err := svc.GetTeamLeaderboard("all", "carbon", 1000, true)
	require.NoError(t, err)
	var forced float64
	for _, e := range entries {
		if e.TeamID == team.ID {
			forced = e.TotalCarbonReductionKg
		}
	}
	assert.Equal(t, 200.0, forced, "force recompute returns fresh 200")
}

func TestJoinByInviteCodeAlreadyInTeam(t *testing.T) {
	db, svc := newTeamServiceDB(t)

	uA := &model.User{OpenID: "ja", Nickname: "JA", InviteCode: "JAINV", Status: "ACTIVE"}
	uB := &model.User{OpenID: "jb", Nickname: "JB", InviteCode: "JBINV", Status: "ACTIVE"}
	require.NoError(t, db.Create(uA).Error)
	require.NoError(t, db.Create(uB).Error)

	teamA := &model.Team{Name: "TA", Type: "FREE", Status: "ACTIVE", InviteCode: "CODEA"}
	require.NoError(t, db.Create(teamA).Error)
	require.NoError(t, db.Create(&model.TeamMember{TeamID: teamA.ID, UserID: uA.ID, Role: "captain"}).Error)

	teamB := &model.Team{Name: "TB", Type: "FREE", Status: "ACTIVE", InviteCode: "CODEB"}
	require.NoError(t, db.Create(teamB).Error)

	// uA already in teamA -> joining teamB must be rejected.
	_, err := svc.JoinByInviteCode(uA.ID, "CODEB")
	require.Error(t, err)
	assert.True(t, errors.Is(err, errcode.ErrAlreadyInTeam), "one-team-per-user enforced")

	// uB (no team) joins teamB successfully.
	joined, err := svc.JoinByInviteCode(uB.ID, "CODEB")
	require.NoError(t, err)
	assert.Equal(t, teamB.ID, joined.ID)

	// unknown code -> invalid.
	_, err = svc.JoinByInviteCode(uB.ID, "NOPE")
	require.Error(t, err)
	assert.True(t, errors.Is(err, errcode.ErrInviteCodeInvalid))
}

func TestGetMyTeamNotInTeam(t *testing.T) {
	db, svc := newTeamServiceDB(t)
	u := &model.User{OpenID: "me", Nickname: "ME", InviteCode: "MEINV", Status: "ACTIVE"}
	require.NoError(t, db.Create(u).Error)

	_, err := svc.GetMyTeam(u.ID)
	require.Error(t, err)
	assert.True(t, errors.Is(err, errcode.ErrNotInTeam), "user with no team -> ErrNotInTeam")
}

func TestGetTeamMembersSortedByCarbon(t *testing.T) {
	db, svc := newTeamServiceDB(t)

	team := &model.Team{Name: "TM", Type: "FREE", Status: "ACTIVE", InviteCode: "TM-TINV"}
	require.NoError(t, db.Create(team).Error)

	// Three members with distinct carbon reductions.
	carbon := []float64{10, 50, 30}
	for i, c := range carbon {
		u := &model.User{OpenID: "tm" + string(rune('a'+i)), Nickname: "TM" + string(rune('a'+i)), InviteCode: "TMINV" + string(rune('a'+i)), Status: "ACTIVE"}
		require.NoError(t, db.Create(u).Error)
		role := "member"
		if i == 0 {
			role = "captain"
		}
		require.NoError(t, db.Create(&model.TeamMember{TeamID: team.ID, UserID: u.ID, Role: role}).Error)
		require.NoError(t, db.Create(&model.CarbonAccount{UserID: u.ID, TotalCarbonReductionKg: c}).Error)
	}

	list, err := svc.GetTeamMembers(team.ID, 0)
	require.NoError(t, err)
	require.Len(t, list.Members, 3)
	// Descending by carbon: 50, 30, 10.
	assert.Equal(t, 50.0, list.Members[0].CarbonReductionKg)
	assert.Equal(t, 30.0, list.Members[1].CarbonReductionKg)
	assert.Equal(t, 10.0, list.Members[2].CarbonReductionKg)
	// The captain (member 0, carbon 10) ranks last, but the role flag is
	// preserved regardless of position.
	assert.True(t, list.Members[2].IsCaptain, "captain flag preserved")
	// Rank assigned 1..n.
	for i, m := range list.Members {
		assert.Equal(t, i+1, m.Rank)
	}
}

func TestCreateTeam(t *testing.T) {
	db, svc := newTeamServiceDB(t)

	u := &model.User{OpenID: "create-team", Nickname: "CT", InviteCode: "CTINV", Status: "ACTIVE"}
	require.NoError(t, db.Create(u).Error)

	// Create a team as captain.
	team, err := svc.CreateTeam("MyTeam", "FREE", u.ID, "MCTINV")
	require.NoError(t, err)
	require.NotNil(t, team)
	assert.Equal(t, "MyTeam", team.Name)
	assert.Equal(t, "ACTIVE", team.Status)

	// Captain should be in the team.
	members, err := svc.GetTeamMembers(team.ID, 0)
	require.NoError(t, err)
	assert.Equal(t, 1, len(members.Members))
	assert.True(t, members.Members[0].IsCaptain)
}

func TestGetTeam_Success(t *testing.T) {
	db, svc := newTeamServiceDB(t)

	team := &model.Team{Name: "GetTeamTest", Type: "FREE", Status: "ACTIVE", InviteCode: "GTINV"}
	require.NoError(t, db.Create(team).Error)

	got, err := svc.GetTeam(team.ID)
	require.NoError(t, err)
	assert.Equal(t, team.ID, got.ID)
	assert.Equal(t, "GetTeamTest", got.Name)
}

func TestGetTeam_NotFound(t *testing.T) {
	_, svc := newTeamServiceDB(t)

	_, err := svc.GetTeam(99999)
	require.Error(t, err)
}

func TestUpdateTeam(t *testing.T) {
	db, svc := newTeamServiceDB(t)

	team := &model.Team{Name: "UpdateTest", Type: "FREE", Status: "ACTIVE", InviteCode: "UTINV"}
	require.NoError(t, db.Create(team).Error)

	// Update team name.
	err := svc.UpdateTeam(team.ID, map[string]interface{}{"name": "NewName"})
	require.NoError(t, err)

	updated, err := svc.GetTeam(team.ID)
	require.NoError(t, err)
	assert.Equal(t, "NewName", updated.Name)
}

func TestDeactivateTeam(t *testing.T) {
	db, svc := newTeamServiceDB(t)

	team := &model.Team{Name: "DeactivateTest", Type: "FREE", Status: "ACTIVE", InviteCode: "DTINV"}
	require.NoError(t, db.Create(team).Error)

	// Deactivate the team.
	err := svc.DeactivateTeam(team.ID)
	require.NoError(t, err)

	updated, err := svc.GetTeam(team.ID)
	require.NoError(t, err)
	assert.Equal(t, "INACTIVE", updated.Status)
}

func TestSetCaptain(t *testing.T) {
	db, svc := newTeamServiceDB(t)

	team := &model.Team{Name: "SetCaptainTest", Type: "FREE", Status: "ACTIVE", InviteCode: "SCINV"}
	require.NoError(t, db.Create(team).Error)

	u1 := &model.User{OpenID: "captain1", Nickname: "C1", InviteCode: "C1INV", Status: "ACTIVE"}
	u2 := &model.User{OpenID: "member1", Nickname: "M1", InviteCode: "M1INV", Status: "ACTIVE"}
	require.NoError(t, db.Create(u1).Error)
	require.NoError(t, db.Create(u2).Error)
	require.NoError(t, db.Create(&model.TeamMember{TeamID: team.ID, UserID: u1.ID, Role: "member"}).Error)
	require.NoError(t, db.Create(&model.TeamMember{TeamID: team.ID, UserID: u2.ID, Role: "member"}).Error)

	// Set u2 as captain.
	err := svc.SetCaptain(team.ID, u2.ID)
	require.NoError(t, err)

	// Verify captain changed.
	members, err := svc.GetTeamMembers(team.ID, 0)
	require.NoError(t, err)
	var foundCaptain bool
	for _, m := range members.Members {
		if m.UserID == u2.ID {
			foundCaptain = m.IsCaptain
		}
	}
	assert.True(t, foundCaptain)
}

func TestRemoveMember(t *testing.T) {
	db, svc := newTeamServiceDB(t)

	team := &model.Team{Name: "RemoveMemberTest", Type: "FREE", Status: "ACTIVE", InviteCode: "RMINV"}
	require.NoError(t, db.Create(team).Error)

	u := &model.User{OpenID: "remove-u", Nickname: "RU", InviteCode: "RUI", Status: "ACTIVE"}
	require.NoError(t, db.Create(u).Error)
	require.NoError(t, db.Create(&model.TeamMember{TeamID: team.ID, UserID: u.ID, Role: "member"}).Error)

	// Remove the member.
	err := svc.RemoveMember(team.ID, u.ID)
	require.NoError(t, err)

	// Verify member is gone.
	members, err := svc.GetTeamMembers(team.ID, 0)
	require.NoError(t, err)
	assert.Equal(t, 0, len(members.Members))
}

func TestListAdminTeams(t *testing.T) {
	db, svc := newTeamServiceDB(t)

	// Create two teams.
	team1 := &model.Team{Name: "AdminTeam1", Type: "FREE", Status: "ACTIVE", InviteCode: "AT1INV"}
	team2 := &model.Team{Name: "AdminTeam2", Type: "FREE", Status: "ACTIVE", InviteCode: "AT2INV"}
	require.NoError(t, db.Create(team1).Error)
	require.NoError(t, db.Create(team2).Error)

	// Admin list should return teams.
	rows, total, err := svc.ListAdminTeams(dto.ListQuery{Page: 1, PageSize: 10})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, total, int64(2))
	assert.GreaterOrEqual(t, len(rows), 2)
}

func TestInvalidateLeaderboards(t *testing.T) {
	db, svc := newTeamServiceDB(t)

	// Create a team and get leaderboard to populate cache.
	team := &model.Team{Name: "InvalidateTest", Type: "FREE", Status: "ACTIVE", InviteCode: "ITINV"}
	require.NoError(t, db.Create(team).Error)
	u := &model.User{OpenID: "inv-u", Nickname: "IU", InviteCode: "IUI", Status: "ACTIVE"}
	require.NoError(t, db.Create(u).Error)
	require.NoError(t, db.Create(&model.TeamMember{TeamID: team.ID, UserID: u.ID, Role: "captain"}).Error)
	require.NoError(t, db.Create(&model.CarbonAccount{UserID: u.ID, TotalCarbonReductionKg: 50}).Error)

	_, err := svc.GetTeamLeaderboard("all", "carbon", 100, false)
	require.NoError(t, err)

	// Invalidate should clear cache (no return value).
	svc.InvalidateLeaderboards()
}
