package service

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// newLeagueServiceDB opens an in-memory DB that ALSO migrates the organizations
// table (required by the SP-3 cross-organization league) and wires a TeamService.
func newLeagueServiceDB(t *testing.T) (*gorm.DB, TeamService) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, e := db.DB(); e == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(
		&model.User{},
		&model.Team{},
		&model.TeamMember{},
		&model.CarbonAccount{},
		&model.Organization{},
		&model.RecyclingOrder{},
		&model.PointsTransaction{},
		&model.SysConfig{},
	))
	svc := NewTeamService(
		repository.NewTeamRepository(db),
		repository.NewUserRepository(db),
		repository.NewCarbonRepository(db),
		repository.NewPointsTransactionRepository(db),
	)
	return db, svc
}

// seedLeagueData creates two organizations, each with one ACTIVE team and members
// whose carbon accounts + points balances produce deterministic, distinct scores:
//   OrgA -> carbon 100 (members 60+40), points 300 (200+100)
//   OrgB -> carbon 30  (member 30),       points 50
// It returns the two org IDs and the first OrgA member's user ID (for cache tests).
func seedLeagueData(t *testing.T, db *gorm.DB) (orgA, orgB, uA1 uint64) {
	t.Helper()
	oA := model.Organization{Name: "OrgA", Type: "SCHOOL", Status: "ACTIVE"}
	oB := model.Organization{Name: "OrgB", Type: "SCHOOL", Status: "ACTIVE"}
	require.NoError(t, db.Create(&oA).Error)
	require.NoError(t, db.Create(&oB).Error)

	// OrgA: one team, two members.
	a1 := model.User{OpenID: "lg_a1", Nickname: "A1", InviteCode: "LGA1", Status: "ACTIVE", PointsBalance: 200}
	a2 := model.User{OpenID: "lg_a2", Nickname: "A2", InviteCode: "LGA2", Status: "ACTIVE", PointsBalance: 100}
	require.NoError(t, db.Create(&a1).Error)
	require.NoError(t, db.Create(&a2).Error)
	require.NoError(t, db.Create(&model.CarbonAccount{UserID: a1.ID, TotalCarbonReductionKg: 60}).Error)
	require.NoError(t, db.Create(&model.CarbonAccount{UserID: a2.ID, TotalCarbonReductionKg: 40}).Error)
	tA := model.Team{Name: "TeamA", Type: "CLASS", Status: "ACTIVE", InviteCode: "LGTA", OrganizationID: &oA.ID}
	require.NoError(t, db.Create(&tA).Error)
	require.NoError(t, db.Create(&model.TeamMember{TeamID: tA.ID, UserID: a1.ID, Role: "captain"}).Error)
	require.NoError(t, db.Create(&model.TeamMember{TeamID: tA.ID, UserID: a2.ID, Role: "member"}).Error)

	// OrgB: one team, one member.
	b1 := model.User{OpenID: "lg_b1", Nickname: "B1", InviteCode: "LGB1", Status: "ACTIVE", PointsBalance: 50}
	require.NoError(t, db.Create(&b1).Error)
	require.NoError(t, db.Create(&model.CarbonAccount{UserID: b1.ID, TotalCarbonReductionKg: 30}).Error)
	tB := model.Team{Name: "TeamB", Type: "CLASS", Status: "ACTIVE", InviteCode: "LGTB", OrganizationID: &oB.ID}
	require.NoError(t, db.Create(&tB).Error)
	require.NoError(t, db.Create(&model.TeamMember{TeamID: tB.ID, UserID: b1.ID, Role: "captain"}).Error)

	return oA.ID, oB.ID, a1.ID
}

func TestTeamFindTeamEntry(t *testing.T) {
	db, svc := newTeamServiceDB(t)
	_ = db

	team := &model.Team{Name: "FindTeam", Type: "FREE", Status: "ACTIVE", InviteCode: "FTINV"}
	require.NoError(t, db.Create(team).Error)
	u := &model.User{OpenID: "ft_u", Nickname: "FT", InviteCode: "FTI", Status: "ACTIVE"}
	require.NoError(t, db.Create(u).Error)
	require.NoError(t, db.Create(&model.TeamMember{TeamID: team.ID, UserID: u.ID, Role: "captain"}).Error)
	require.NoError(t, db.Create(&model.CarbonAccount{UserID: u.ID, TotalCarbonReductionKg: 100}).Error)

	_, err := svc.GetTeamLeaderboard("all", "carbon", 100, false)
	require.NoError(t, err)

	ts, ok := svc.(*teamService)
	require.True(t, ok)
	entry, err := ts.findTeamEntry(team.ID, "all", "carbon")
	require.NoError(t, err)
	require.NotNil(t, entry)
	require.Equal(t, team.ID, entry.TeamID)
}

func TestTeamGetMyTeam_InTeam(t *testing.T) {
	db, svc := newTeamServiceDB(t)

	team := &model.Team{Name: "MyTeam", Type: "FREE", Status: "ACTIVE", InviteCode: "MTINV"}
	require.NoError(t, db.Create(team).Error)
	u := &model.User{OpenID: "myteam_u", Nickname: "MT", InviteCode: "MTI", Status: "ACTIVE"}
	require.NoError(t, db.Create(u).Error)
	require.NoError(t, db.Create(&model.TeamMember{TeamID: team.ID, UserID: u.ID, Role: "captain"}).Error)
	require.NoError(t, db.Create(&model.CarbonAccount{UserID: u.ID, TotalCarbonReductionKg: 200}).Error)

	resp, err := svc.GetMyTeam(u.ID)
	require.NoError(t, err)
	require.NotNil(t, resp)
	require.Equal(t, team.ID, resp.TeamID)
	require.Equal(t, "captain", resp.Role)
}

func TestTeamUpdateTeam_CaptainChange(t *testing.T) {
	db, svc := newTeamServiceDB(t)

	team := &model.Team{Name: "UpdateCap", Type: "FREE", Status: "ACTIVE", InviteCode: "UCAP"}
	require.NoError(t, db.Create(team).Error)
	u1 := &model.User{OpenID: "uc1", Nickname: "UC1", InviteCode: "UC1I", Status: "ACTIVE"}
	u2 := &model.User{OpenID: "uc2", Nickname: "UC2", InviteCode: "UC2I", Status: "ACTIVE"}
	require.NoError(t, db.Create(u1).Error)
	require.NoError(t, db.Create(u2).Error)
	require.NoError(t, db.Create(&model.TeamMember{TeamID: team.ID, UserID: u1.ID, Role: "captain"}).Error)
	require.NoError(t, db.Create(&model.TeamMember{TeamID: team.ID, UserID: u2.ID, Role: "member"}).Error)

	err := svc.UpdateTeam(team.ID, map[string]interface{}{"captain_user_id": u2.ID})
	require.NoError(t, err)

	updated, err := svc.GetTeam(team.ID)
	require.NoError(t, err)
	require.Equal(t, u2.ID, updated.CaptainUserID)
}

func TestTeamUpdateTeam_NameOnly(t *testing.T) {
	db, svc := newTeamServiceDB(t)

	team := &model.Team{Name: "OrigName", Type: "FREE", Status: "ACTIVE", InviteCode: "UNAM"}
	require.NoError(t, db.Create(team).Error)

	err := svc.UpdateTeam(team.ID, map[string]interface{}{"name": "NewName"})
	require.NoError(t, err)

	updated, _ := svc.GetTeam(team.ID)
	require.Equal(t, "NewName", updated.Name)
}

// TestTeamGetLeagueLeaderboard_OrgRanking verifies the org-level league returns
// organizations ranked by carbon score DESC with correct member/team counts and
// percentile tiers. Previously this path was covered by tests that DISCARDED the
// error (so they passed even when the league silently failed); now it is a hard
// behavioral assertion.
func TestTeamGetLeagueLeaderboard_OrgRanking(t *testing.T) {
	db, svc := newLeagueServiceDB(t)
	orgA, orgB, _ := seedLeagueData(t, db)

	res, err := svc.GetLeagueLeaderboard(nil, "all", "carbon", 10, false)
	require.NoError(t, err, "org-level league must compute once organizations are migrated")
	require.NotNil(t, res)
	require.Len(t, res.Entries, 2, "two organizations seeded")

	require.Equal(t, int64(orgA), res.Entries[0].OrgID)
	require.Equal(t, "OrgA", res.Entries[0].OrgName)
	require.Equal(t, 100.0, res.Entries[0].Score)
	require.Equal(t, 1, res.Entries[0].Rank)
	require.Equal(t, 2, res.Entries[0].MemberCount)
	require.Equal(t, 1, res.Entries[0].TeamCount)
	require.Equal(t, "S", res.Entries[0].Tier, "rank 1 of 2 -> top 5% tier S")

	require.Equal(t, int64(orgB), res.Entries[1].OrgID)
	require.Equal(t, "OrgB", res.Entries[1].OrgName)
	require.Equal(t, 30.0, res.Entries[1].Score)
	require.Equal(t, 2, res.Entries[1].Rank)
	require.Equal(t, 1, res.Entries[1].MemberCount)
	require.Equal(t, "C", res.Entries[1].Tier, "rank 2 of 2 -> tier C")
}

// TestTeamGetLeagueLeaderboard_Scopes verifies every time scope executes the
// organization aggregation without error. The windowed scopes (week/month) sum
// VERIFIED recycling orders — with none seeded they must correctly total 0 and
// fall back to the name tie-break (OrgA before OrgB). This proves the windowed
// path runs and does NOT leak all-time carbon totals.
func TestTeamGetLeagueLeaderboard_Scopes(t *testing.T) {
	db, svc := newLeagueServiceDB(t)
	orgA, orgB, _ := seedLeagueData(t, db)

	allRes, err := svc.GetLeagueLeaderboard(nil, "all", "carbon", 10, false)
	require.NoError(t, err)
	require.Len(t, allRes.Entries, 2)
	require.Equal(t, 100.0, allRes.Entries[0].Score)
	require.Equal(t, 30.0, allRes.Entries[1].Score)

	for _, scope := range []string{"week", "month"} {
		res, err := svc.GetLeagueLeaderboard(nil, scope, "carbon", 10, false)
		require.NoError(t, err, "scope %s must not error", scope)
		require.Len(t, res.Entries, 2, "scope %s: both orgs present", scope)
		require.Equal(t, 0.0, res.Entries[0].Score, "scope %s: no verified recycling -> 0", scope)
		require.Equal(t, 0.0, res.Entries[1].Score, "scope %s: no verified recycling -> 0", scope)
		require.Equal(t, int64(orgA), res.Entries[0].OrgID, "scope %s: tie-break puts OrgA first", scope)
		require.Equal(t, int64(orgB), res.Entries[1].OrgID)
	}
}

// TestTeamGetLeagueLeaderboard_Metrics verifies carbon vs points metrics produce
// distinct, correctly-aggregated org scores (points sums users' points_balance).
func TestTeamGetLeagueLeaderboard_Metrics(t *testing.T) {
	db, svc := newLeagueServiceDB(t)
	orgA, orgB, _ := seedLeagueData(t, db)

	carbonRes, err := svc.GetLeagueLeaderboard(nil, "all", "carbon", 10, false)
	require.NoError(t, err)
	require.Equal(t, 100.0, carbonRes.Entries[0].Score)

	pointsRes, err := svc.GetLeagueLeaderboard(nil, "all", "points", 10, false)
	require.NoError(t, err)
	require.Len(t, pointsRes.Entries, 2)
	// OrgA points = 200 + 100 = 300, OrgB points = 50.
	require.Equal(t, 300.0, pointsRes.Entries[0].Score)
	require.Equal(t, 50.0, pointsRes.Entries[1].Score)
	require.Equal(t, int64(orgA), pointsRes.Entries[0].OrgID)
	require.Equal(t, int64(orgB), pointsRes.Entries[1].OrgID)
}

// TestTeamGetLeagueLeaderboard_DrillDown verifies the org drill-down returns only
// the teams of the requested organization, with team-level score/member counts.
func TestTeamGetLeagueLeaderboard_DrillDown(t *testing.T) {
	db, svc := newLeagueServiceDB(t)
	orgA, _, _ := seedLeagueData(t, db)

	res, err := svc.GetLeagueLeaderboard(&orgA, "all", "carbon", 10, false)
	require.NoError(t, err, "org drill-down must compute")
	require.NotNil(t, res)
	require.NotNil(t, res.OrgID)
	require.Equal(t, int64(orgA), *res.OrgID)
	require.Len(t, res.Entries, 1, "only OrgA's team is returned")
	require.Equal(t, "TeamA", res.Entries[0].OrgName, "drill-down labels rows by team name")
	require.Equal(t, 100.0, res.Entries[0].Score)
	require.Equal(t, 2, res.Entries[0].MemberCount)
	require.Equal(t, 1, res.Entries[0].Rank)
}

// TestTeamGetLeagueLeaderboard_Cache verifies the league cache serves a stale
// value on a non-forced read and recomputes on force=true — real cache semantics,
// not a no-op smoke test that only checks "the function exists".
func TestTeamGetLeagueLeaderboard_Cache(t *testing.T) {
	db, svc := newLeagueServiceDB(t)
	_, _, uA1 := seedLeagueData(t, db)

	first, err := svc.GetLeagueLeaderboard(nil, "all", "carbon", 10, false)
	require.NoError(t, err)
	require.Equal(t, 100.0, first.Entries[0].Score)

	// Drop uA1's carbon from 60 -> 0; OrgA's true score becomes 40.
	require.NoError(t, db.Model(&model.CarbonAccount{}).Where("user_id = ?", uA1).Update("total_carbon_reduction_kg", 0).Error)

	// Non-forced read returns the cached (stale) 100.
	stale, err := svc.GetLeagueLeaderboard(nil, "all", "carbon", 10, false)
	require.NoError(t, err)
	require.Equal(t, 100.0, stale.Entries[0].Score, "cache hit returns stale value")

	// Forced read recomputes -> 40.
	fresh, err := svc.GetLeagueLeaderboard(nil, "all", "carbon", 10, true)
	require.NoError(t, err)
	require.Equal(t, 40.0, fresh.Entries[0].Score, "force=true recomputes")
}
