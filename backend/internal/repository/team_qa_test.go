package repository

// Independent adversarial QA tests for the R11 team-leaderboard aggregation
// (TeamRepository.TeamAggRows / AggregateForTeams). These are written from the
// QA seat — seeded independently (mirroring the contract_test.go setup pattern
// but with its own helpers) to prove the aggregation SQL is correct at the
// boundary, not just green on the engineer's happy-path tests.

import (
	"fmt"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func qaNewTeamDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open in-memory sqlite: %v", err)
	}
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
	); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}
	return db
}

// qaNewUser inserts a user with a guaranteed-unique invite code and returns its id.
func qaNewUser(t *testing.T, db *gorm.DB, idx int, points int) uint64 {
	t.Helper()
	u := &model.User{
		OpenID:        fmt.Sprintf("qa-u-%d", idx),
		Nickname:      fmt.Sprintf("QA%d", idx),
		InviteCode:    fmt.Sprintf("QA-UINV-%d", idx),
		Status:        "ACTIVE",
		PointsBalance: points,
	}
	require.NoError(t, db.Create(u).Error)
	return u.ID
}

// qaNewTeam inserts a team with a guaranteed-unique invite code and explicit created_at.
func qaNewTeam(t *testing.T, db *gorm.DB, name, inviteCode string, createdAt time.Time) uint64 {
	t.Helper()
	team := &model.Team{
		Name:       name,
		Type:       "FREE",
		Status:     "ACTIVE",
		InviteCode: inviteCode,
		CreatedAt:  createdAt,
	}
	require.NoError(t, db.Create(team).Error)
	return team.ID
}

func qaAddMember(t *testing.T, db *gorm.DB, teamID, userID uint64, role string) {
	t.Helper()
	require.NoError(t, db.Create(&model.TeamMember{TeamID: teamID, UserID: userID, Role: role}).Error)
}

func qaSetCarbon(t *testing.T, db *gorm.DB, userID uint64, carbon float64) {
	t.Helper()
	require.NoError(t, db.Create(&model.CarbonAccount{UserID: userID, TotalCarbonReductionKg: carbon}).Error)
}

func qaScoreByTeam(rows []TeamAggRow) map[uint64]float64 {
	out := map[uint64]float64{}
	for _, r := range rows {
		out[r.TeamID] = r.Score
	}
	return out
}

func qaCountByTeam(rows []TeamAggRow) map[uint64]int {
	out := map[uint64]int{}
	for _, r := range rows {
		out[r.TeamID] = r.MemberCount
	}
	return out
}

// TestQATeamAggRows_MultiMemberCarbon: a team's carbon score = SUM of its
// members' total_carbon_reduction_kg, with correct member_count.
func TestQATeamAggRows_MultiMemberCarbon(t *testing.T) {
	db := qaNewTeamDB(t)
	repo := NewTeamRepository(db)

	t1 := qaNewTeam(t, db, "T1", "QA-T1", time.Now())
	for i, c := range []float64{100, 50, 25} {
		u := qaNewUser(t, db, 1000+i, 0)
		qaAddMember(t, db, t1, u, "member")
		qaSetCarbon(t, db, u, c)
	}

	t2 := qaNewTeam(t, db, "T2", "QA-T2", time.Now())
	for i, c := range []float64{10, 10} {
		u := qaNewUser(t, db, 2000+i, 0)
		qaAddMember(t, db, t2, u, "member")
		qaSetCarbon(t, db, u, c)
	}

	rows, err := repo.TeamAggRows("all", "carbon", time.Time{}, time.Time{}, 100)
	require.NoError(t, err)

	score := qaScoreByTeam(rows)
	count := qaCountByTeam(rows)
	assert.Equal(t, 175.0, score[t1], "T1 carbon = 100+50+25")
	assert.Equal(t, 20.0, score[t2], "T2 carbon = 10+10")
	assert.Equal(t, 3, count[t1], "T1 member count = 3")
	assert.Equal(t, 2, count[t2], "T2 member count = 2")

	// Highest score ranks first.
	require.GreaterOrEqual(t, len(rows), 2)
	assert.Equal(t, t1, rows[0].TeamID, "T1 (175) ranks before T2 (20)")
}

// TestQATeamAggRows_MetricNoCrosstalk: carbon and points aggregations must read
// from their OWN source tables and never contaminate each other.
func TestQATeamAggRows_MetricNoCrosstalk(t *testing.T) {
	db := qaNewTeamDB(t)
	repo := NewTeamRepository(db)

	team := qaNewTeam(t, db, "MIX", "QA-MIX", time.Now())
	// member A: carbon 100, points balance 5
	uA := qaNewUser(t, db, 3001, 5)
	qaAddMember(t, db, team, uA, "captain")
	qaSetCarbon(t, db, uA, 100)
	// member B: carbon 50, points balance 3
	uB := qaNewUser(t, db, 3002, 3)
	qaAddMember(t, db, team, uB, "member")
	qaSetCarbon(t, db, uB, 50)

	carbonRows, err := repo.TeamAggRows("all", "carbon", time.Time{}, time.Time{}, 100)
	require.NoError(t, err)
	pointsRows, err := repo.TeamAggRows("all", "points", time.Time{}, time.Time{}, 100)
	require.NoError(t, err)

	cScore := qaScoreByTeam(carbonRows)[team]
	pScore := qaScoreByTeam(pointsRows)[team]

	assert.Equal(t, 150.0, cScore, "carbon = SUM(carbon_accounts) = 100+50")
	assert.Equal(t, 8.0, pScore, "points = SUM(users.points_balance) = 5+3")
	// The two metrics must NOT cross-contaminate (carbon must not read points, vice versa).
	assert.NotEqual(t, cScore, pScore, "carbon score and points score are distinct sources")
	assert.Equal(t, 150.0, cScore, "carbon aggregation did NOT leak points balance")
	assert.Equal(t, 8.0, pScore, "points aggregation did NOT leak carbon account")
}

// TestQATeamAggRows_DeterministicTieBreak: when scores tie, order must be
// created_at ASC, then id ASC.
func TestQATeamAggRows_DeterministicTieBreak(t *testing.T) {
	db := qaNewTeamDB(t)
	repo := NewTeamRepository(db)

	base := time.Date(2024, 3, 1, 12, 0, 0, 0, time.UTC)
	// Three teams with the SAME carbon score (one member of 30 each) but distinct
	// created_at so the tie-break is exercised on created_at.
	mk := func(name, code string, created time.Time) uint64 {
		tid := qaNewTeam(t, db, name, code, created)
		u := qaNewUser(t, db, int(tid), 0)
		qaAddMember(t, db, tid, u, "captain")
		qaSetCarbon(t, db, u, 30)
		return tid
	}
	// Insertion order is intentionally NOT created_at order:
	earliest := mk("E", "QA-E", base)                // created first in time
	middle := mk("M", "QA-M", base.Add(time.Hour))   // created second
	latest := mk("L", "QA-L", base.Add(2*time.Hour)) // created third

	rows, err := repo.TeamAggRows("all", "carbon", time.Time{}, time.Time{}, 100)
	require.NoError(t, err)
	// All three tie at score 30; deterministic order: created_at ASC.
	var tieOrder []uint64
	for _, r := range rows {
		if r.TeamID == earliest || r.TeamID == middle || r.TeamID == latest {
			tieOrder = append(tieOrder, r.TeamID)
		}
	}
	require.Len(t, tieOrder, 3)
	assert.Equal(t, []uint64{earliest, middle, latest}, tieOrder,
		"tie at score 30 ordered by created_at ASC")

	// Equal created_at -> id ASC tie-break.
	eqTime := time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC)
	x := mk("X", "QA-X", eqTime)
	y := mk("Y", "QA-Y", eqTime) // larger id (created after x)
	rows2, err := repo.TeamAggRows("all", "carbon", time.Time{}, time.Time{}, 100)
	require.NoError(t, err)
	var idTie []uint64
	for _, r := range rows2 {
		if r.TeamID == x || r.TeamID == y {
			idTie = append(idTie, r.TeamID)
		}
	}
	require.Len(t, idTie, 2)
	assert.True(t, idTie[0] < idTie[1], "equal created_at -> ordered by id ASC")
	assert.Equal(t, x, idTie[0], "smaller id (x) comes first")
}

// TestQATeamAggRows_EmptyTeamAtTail: a team with no members scores 0, has
// member_count 0, and appears at the tail of the ranking.
func TestQATeamAggRows_EmptyTeamAtTail(t *testing.T) {
	db := qaNewTeamDB(t)
	repo := NewTeamRepository(db)

	populated := qaNewTeam(t, db, "POP", "QA-POP", time.Now())
	up := qaNewUser(t, db, 4001, 0)
	qaAddMember(t, db, populated, up, "captain")
	qaSetCarbon(t, db, up, 10)

	empty := qaNewTeam(t, db, "EMPTY", "QA-EMPTY", time.Now()) // no members

	rows, err := repo.TeamAggRows("all", "carbon", time.Time{}, time.Time{}, 100)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(rows), 2)

	score := qaScoreByTeam(rows)
	count := qaCountByTeam(rows)
	assert.Equal(t, 0.0, score[empty], "empty team carbon score = 0")
	assert.Equal(t, 0, count[empty], "empty team member_count = 0")
	assert.Equal(t, 10.0, score[populated])

	// Empty (score 0) must be after the positive-scored team (tail of ranking).
	popIdx, emptyIdx := -1, -1
	for i, r := range rows {
		if r.TeamID == populated {
			popIdx = i
		}
		if r.TeamID == empty {
			emptyIdx = i
		}
	}
	require.GreaterOrEqual(t, emptyIdx, 0)
	require.GreaterOrEqual(t, popIdx, 0)
	assert.Greater(t, emptyIdx, popIdx, "empty team (score 0) ranks after positive team")
	assert.Equal(t, rows[len(rows)-1].TeamID, empty, "empty team is last row")
}

// TestQATeamAggRows_AllZeroNoCrash: teams whose members have NO carbon account
// still rank (score 0) without error or panic.
func TestQATeamAggRows_AllZeroNoCrash(t *testing.T) {
	db := qaNewTeamDB(t)
	repo := NewTeamRepository(db)

	for i := 0; i < 3; i++ {
		team := qaNewTeam(t, db, fmt.Sprintf("Z%d", i), fmt.Sprintf("QA-Z%d", i), time.Now())
		u := qaNewUser(t, db, 5000+i, 0)
		qaAddMember(t, db, team, u, "member")
		// Intentionally do NOT create a CarbonAccount for this member.
	}

	rows, err := repo.TeamAggRows("all", "carbon", time.Time{}, time.Time{}, 100)
	require.NoError(t, err)
	require.Len(t, rows, 3, "three teams returned")
	for _, r := range rows {
		assert.Equal(t, 0.0, r.Score, "no carbon account -> score 0, not error")
		assert.Equal(t, 1, r.MemberCount, "member still counted via team_members")
	}
}

// TestQAAggregateForTeams_Isolation: AggregateForTeams restricts to the supplied
// ids and returns correct scores for exactly those teams.
func TestQAAggregateForTeams_Isolation(t *testing.T) {
	db := qaNewTeamDB(t)
	repo := NewTeamRepository(db)

	makeTeam := func(code string, carbon float64) uint64 {
		tid := qaNewTeam(t, db, code, code, time.Now())
		u := qaNewUser(t, db, int(tid), 0)
		qaAddMember(t, db, tid, u, "captain")
		qaSetCarbon(t, db, u, carbon)
		return tid
	}
	t1 := makeTeam("QA-A1", 100)
	t2 := makeTeam("QA-A2", 50)
	t3 := makeTeam("QA-A3", 20)

	agg, err := repo.AggregateForTeams([]uint64{t1, t3}, "all", "carbon", time.Time{}, time.Time{})
	require.NoError(t, err)
	require.Len(t, agg, 2, "only the requested ids are aggregated")
	assert.Equal(t, 100.0, agg[t1].Score)
	assert.Equal(t, 20.0, agg[t3].Score)
	_, ok := agg[t2]
	assert.False(t, ok, "t2 must be absent from the filtered aggregation")
}

// TestQATeamAggRows_InactiveExcludedFromCount: an INACTIVE team is excluded from
// the ranking entirely (not just zeroed).
func TestQATeamAggRows_InactiveExcluded(t *testing.T) {
	db := qaNewTeamDB(t)
	repo := NewTeamRepository(db)

	active := qaNewTeam(t, db, "ACT", "QA-ACT", time.Now())
	ua := qaNewUser(t, db, 6001, 0)
	qaAddMember(t, db, active, ua, "captain")
	qaSetCarbon(t, db, ua, 77)

	inactive := qaNewTeam(t, db, "INA", "QA-INA", time.Now())
	ui := qaNewUser(t, db, 6002, 0)
	qaAddMember(t, db, inactive, ui, "captain")
	qaSetCarbon(t, db, ui, 9999)
	// Flip the status to INACTIVE.
	require.NoError(t, db.Model(&model.Team{}).Where("id = ?", inactive).Update("status", "INACTIVE").Error)

	rows, err := repo.TeamAggRows("all", "carbon", time.Time{}, time.Time{}, 100)
	require.NoError(t, err)
	for _, r := range rows {
		assert.NotEqual(t, inactive, r.TeamID, "inactive team must not appear in ranking")
	}
	score := qaScoreByTeam(rows)
	assert.Equal(t, 77.0, score[active], "only the active team contributes")
}
