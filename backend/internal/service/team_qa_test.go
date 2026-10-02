package service

// Independent adversarial QA tests for the R11 team leaderboard service layer
// (TeamService). Written from the QA seat, seeded independently of the
// engineer's happy-path tests, to prove Tier thresholds, cache isolation,
// join semantics and boundary handling at the boundary — not just green.

import (
	"errors"
	"fmt"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/errcode"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func qaNewTeamServiceDB(t *testing.T) (*gorm.DB, TeamService) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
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
		t.Fatalf("migrate: %v", err)
	}
	repo := repository.NewTeamRepository(db)
	svc := NewTeamService(repo, repository.NewUserRepository(db), repository.NewCarbonRepository(db), repository.NewPointsTransactionRepository(db))
	return db, svc
}

// qaNewUser inserts a user with a unique invite code and returns its id.
func qaNewUser(t *testing.T, db *gorm.DB, idx int, points int) uint64 {
	t.Helper()
	u := &model.User{
		OpenID:        fmt.Sprintf("qa-svc-u-%d", idx),
		Nickname:      fmt.Sprintf("QAS%d", idx),
		InviteCode:    fmt.Sprintf("QA-SVC-UINV-%d", idx),
		Status:        "ACTIVE",
		PointsBalance: points,
	}
	require.NoError(t, db.Create(u).Error)
	return u.ID
}

// qaNewTeam creates a team with a unique invite code and an optional captain
// member (returns the team id, captain user id).
func qaNewTeam(t *testing.T, db *gorm.DB, name, code string, carbon float64) (uint64, uint64) {
	t.Helper()
	team := &model.Team{Name: name, Type: "FREE", Status: "ACTIVE", InviteCode: code}
	require.NoError(t, db.Create(team).Error)
	cap := qaNewUser(t, db, int(team.ID), 0)
	require.NoError(t, db.Create(&model.TeamMember{TeamID: team.ID, UserID: cap, Role: "captain"}).Error)
	require.NoError(t, db.Create(&model.CarbonAccount{UserID: cap, TotalCarbonReductionKg: carbon}).Error)
	return team.ID, cap
}

// qaCarbonScoreOf finds a team's TotalCarbonReductionKg in leaderboard entries.
func qaCarbonScoreOf(entries []TeamLeaderboardEntry, teamID uint64) (float64, bool) {
	for _, e := range entries {
		if e.TeamID == teamID {
			return e.TotalCarbonReductionKg, true
		}
	}
	return 0, false
}

// qaPointsScoreOf finds a team's TotalPoints in leaderboard entries.
func qaPointsScoreOf(entries []TeamLeaderboardEntry, teamID uint64) (float64, bool) {
	for _, e := range entries {
		if e.TeamID == teamID {
			return e.TotalPoints, true
		}
	}
	return 0, false
}

// TestQATierBoundaries20Teams: exactly 20 teams with distinct decreasing scores.
// Expected mapping (ceil math, arch §3.3):
//
//	rank 1 -> S ; ranks 2-4 -> A ; ranks 5-10 -> B ; ranks 11-16 -> C ; ranks 17-20 -> D
func TestQATierBoundaries20Teams(t *testing.T) {
	db, svc := qaNewTeamServiceDB(t)

	for i := 1; i <= 20; i++ {
		// Distinct decreasing carbon: team(i) gets (21-i)*100 -> 2000..100.
		carbon := float64((21 - i) * 100)
		qaNewTeam(t, db, fmt.Sprintf("T%d", i), fmt.Sprintf("QA-TIER-%02d", i), carbon)
	}

	entries, err := svc.GetTeamLeaderboard("all", "carbon", 1000, true)
	require.NoError(t, err)
	require.Len(t, entries, 20, "all 20 teams ranked")

	expected := func(rank int) string {
		switch {
		case rank <= 1:
			return "S"
		case rank <= 4:
			return "A"
		case rank <= 10:
			return "B"
		case rank <= 16:
			return "C"
		default:
			return "D"
		}
	}
	for i, e := range entries {
		rank := i + 1
		assert.Equal(t, rank, e.Rank, "rank is sequential")
		assert.Equal(t, expected(rank), e.Tier,
			"team at rank %d: tier %s", rank, expected(rank))
		// Tier must be exactly what TierOf computes (single source of truth).
		assert.Equal(t, svc.TierOf(rank, 20), e.Tier, "entry tier matches TierOf(rank,20)")
	}
	// Spot checks on the precise boundary ranks.
	assert.Equal(t, "S", entries[0].Tier, "rank 1 = S")
	assert.Equal(t, "A", entries[1].Tier, "rank 2 = A")
	assert.Equal(t, "A", entries[3].Tier, "rank 4 = A")
	assert.Equal(t, "B", entries[4].Tier, "rank 5 = B (boundary A->B)")
	assert.Equal(t, "B", entries[9].Tier, "rank 10 = B (boundary B->C)")
	assert.Equal(t, "C", entries[10].Tier, "rank 11 = C (boundary B->C)")
	assert.Equal(t, "C", entries[15].Tier, "rank 16 = C (boundary C->D)")
	assert.Equal(t, "D", entries[16].Tier, "rank 17 = D (boundary C->D)")
	assert.Equal(t, "D", entries[19].Tier, "rank 20 = D")
}

// TestQATierCeilBoundary21Teams: with 21 teams, 5% rounds UP via ceil so ranks
// 1-2 fall in S (ceil(0.05*21)=2). This distinguishes ceil from truncation.
func TestQATierCeilBoundary21Teams(t *testing.T) {
	db, svc := qaNewTeamServiceDB(t)

	for i := 1; i <= 21; i++ {
		carbon := float64((22 - i) * 100) // 2100..100, distinct decreasing
		qaNewTeam(t, db, fmt.Sprintf("U%d", i), fmt.Sprintf("QA-CEIL-%02d", i), carbon)
	}

	entries, err := svc.GetTeamLeaderboard("all", "carbon", 1000, true)
	require.NoError(t, err)
	require.Len(t, entries, 21)

	// ceil(0.05*21)=2 -> ranks 1-2 = S
	assert.Equal(t, "S", entries[0].Tier, "rank 1 = S")
	assert.Equal(t, "S", entries[1].Tier, "rank 2 = S (5% rounded UP via ceil)")
	// ceil(0.20*21)=5 -> rank 3-5 = A
	assert.Equal(t, "A", entries[2].Tier, "rank 3 = A (boundary S->A)")
	assert.Equal(t, "A", entries[4].Tier, "rank 5 = A (boundary A->B)")
	// ceil(0.50*21)=11 -> rank 6-11 = B
	assert.Equal(t, "B", entries[5].Tier, "rank 6 = B")
	assert.Equal(t, "B", entries[10].Tier, "rank 11 = B (boundary B->C)")
	// ceil(0.80*21)=17 -> rank 12-17 = C
	assert.Equal(t, "C", entries[11].Tier, "rank 12 = C")
	assert.Equal(t, "C", entries[16].Tier, "rank 17 = C (boundary C->D)")
	// ranks 18-21 = D
	assert.Equal(t, "D", entries[17].Tier, "rank 18 = D")
	assert.Equal(t, "D", entries[20].Tier, "rank 21 = D")
}

// TestQACacheNoCrosstalk: distinct scope:metric cache keys must return distinct,
// correct values (no key collision crosstalk). team A: carbon=150, points=8,
// week-window carbon=0 (no recycling orders) — all three differ, so any
// collision is detectable.
func TestQACacheNoCrosstalk(t *testing.T) {
	db, svc := qaNewTeamServiceDB(t)

	teamA, _ := qaNewTeam(t, db, "CA", "QA-CACHE-A", 150)
	// Give team A's captain a points balance of 8 so points metric reads 8.
	require.NoError(t, db.Model(&model.User{}).Where("id = ?", qaFindCaptain(db, teamA)).Update("points_balance", 8).Error)

	// Compute and cache all three distinct keys (force to be sure they're stored).
	cEntries, err := svc.GetTeamLeaderboard("all", "carbon", 1000, true)
	require.NoError(t, err)
	pEntries, err := svc.GetTeamLeaderboard("all", "points", 1000, true)
	require.NoError(t, err)
	wEntries, err := svc.GetTeamLeaderboard("week", "carbon", 1000, true)
	require.NoError(t, err)

	cAll, ok := qaCarbonScoreOf(cEntries, teamA)
	require.True(t, ok)
	pAll, ok := qaPointsScoreOf(pEntries, teamA)
	require.True(t, ok)
	wAll, ok := qaCarbonScoreOf(wEntries, teamA)
	require.True(t, ok)

	assert.Equal(t, 150.0, cAll, "all:carbon = 150")
	assert.Equal(t, 8.0, pAll, "all:points = 8")
	assert.Equal(t, 0.0, wAll, "week:carbon = 0 (no recycling orders in window)")
	// All three distinct -> a single colliding cache key would surface here.
	require.NotEqual(t, cAll, pAll, "carbon != points (sources differ)")
	require.NotEqual(t, cAll, wAll, "all:carbon != week:carbon (scope differs)")
	require.NotEqual(t, pAll, wAll, "all:points != week:carbon")

	// The discriminator: re-read all:carbon WITHOUT force. If the cache key
	// ignored metric/scope and collided, this would return the points (8) or
	// week (0) value instead of the carbon (150) value.
	cAgain, err := svc.GetTeamLeaderboard("all", "carbon", 1000, false)
	require.NoError(t, err)
	cAgainScore, ok := qaCarbonScoreOf(cAgain, teamA)
	require.True(t, ok)
	assert.Equal(t, 150.0, cAgainScore, "cache hit for all:carbon returns its own value (no metric/scope crosstalk)")

	// Mutate the underlying carbon account; the stale all:carbon cache must hold.
	require.NoError(t, db.Model(&model.CarbonAccount{}).Where("user_id = ?", qaFindCaptain(db, teamA)).Update("total_carbon_reduction_kg", 300).Error)
	stale, err := svc.GetTeamLeaderboard("all", "carbon", 1000, false)
	require.NoError(t, err)
	staleScore, _ := qaCarbonScoreOf(stale, teamA)
	assert.Equal(t, 150.0, staleScore, "without force the stale cached carbon value (150) is returned")

	// The points key must remain isolated and correct (still 8, and crucially
	// not the mutated carbon value) — proves metric keys do not collide.
	pStale, err := svc.GetTeamLeaderboard("all", "points", 1000, false)
	require.NoError(t, err)
	pStaleScore, _ := qaPointsScoreOf(pStale, teamA)
	assert.Equal(t, 8.0, pStaleScore, "all:points cache isolated from carbon mutation")

	// Force refresh reflects the new carbon value.
	fresh, err := svc.GetTeamLeaderboard("all", "carbon", 1000, true)
	require.NoError(t, err)
	freshScore, _ := qaCarbonScoreOf(fresh, teamA)
	assert.Equal(t, 300.0, freshScore, "force recompute reflects mutated carbon (300)")
}

// qaFindCaptain returns the user id of the team's captain member.
func qaFindCaptain(db *gorm.DB, teamID uint64) uint64 {
	var m model.TeamMember
	if err := db.Where("team_id = ? AND role = ?", teamID, "captain").First(&m).Error; err != nil {
		return 0
	}
	return m.UserID
}

// TestQAJoinByInviteCodeEdgeCases: invalid code, happy path role, repeat-join
// guard, and captain-as-member cannot be re-added.
func TestQAJoinByInviteCodeEdgeCases(t *testing.T) {
	db, svc := qaNewTeamServiceDB(t)

	// Team A with captain uA.
	_, capA := qaNewTeam(t, db, "JA", "QA-JOIN-A", 0)
	// Team B (joinable) with its own captain.
	teamB, _ := qaNewTeam(t, db, "JB", "QA-JOIN-B", 0)

	// A free user who belongs to no team.
	freeUser := qaNewUser(t, db, 90001, 0)

	// 1) Invalid code -> ErrInviteCodeInvalid.
	_, err := svc.JoinByInviteCode(freeUser, "NOPE")
	require.Error(t, err)
	assert.True(t, errors.Is(err, errcode.ErrInviteCodeInvalid), "invalid code -> ErrInviteCodeInvalid")

	// 2) Valid code -> user added as role 'member'.
	joined, err := svc.JoinByInviteCode(freeUser, "QA-JOIN-B")
	require.NoError(t, err)
	assert.Equal(t, teamB, joined.ID)
	var mem model.TeamMember
	require.NoError(t, db.Where("user_id = ?", freeUser).First(&mem).Error)
	assert.Equal(t, teamB, mem.TeamID)
	assert.Equal(t, "member", mem.Role, "join via invite code -> role 'member'")

	// 3) Repeat join (already in team B) -> ErrAlreadyInTeam.
	_, err = svc.JoinByInviteCode(freeUser, "QA-JOIN-B")
	require.Error(t, err)
	assert.True(t, errors.Is(err, errcode.ErrAlreadyInTeam), "repeat join -> ErrAlreadyInTeam")

	// 4) Captain of team A joining a different team -> ErrAlreadyInTeam
	//    (one-team-per-user; captain is already a member of team A).
	_, err = svc.JoinByInviteCode(capA, "QA-JOIN-B")
	require.Error(t, err)
	assert.True(t, errors.Is(err, errcode.ErrAlreadyInTeam), "captain already in a team cannot join another")

	// 5) Captain re-joining OWN team via invite code -> ErrAlreadyInTeam
	//    (already a member, must not be re-inserted as a regular member).
	_, err = svc.JoinByInviteCode(capA, "QA-JOIN-A")
	require.Error(t, err)
	assert.True(t, errors.Is(err, errcode.ErrAlreadyInTeam), "captain cannot be re-added to own team")

	var capRow model.TeamMember
	require.NoError(t, db.Where("user_id = ?", capA).First(&capRow).Error)
	assert.Equal(t, "captain", capRow.Role, "captain role preserved (not demoted/re-inserted)")
	// Exactly one membership row for the captain (no duplicate insert).
	var capCount int64
	require.NoError(t, db.Model(&model.TeamMember{}).Where("user_id = ?", capA).Count(&capCount).Error)
	assert.Equal(t, int64(1), capCount, "captain has exactly one membership row")
}

// TestQABoundariesSingleEmptyAllZero: single-member team, empty team, and a team
// whose members have no carbon account all rank without crashing.
func TestQABoundariesSingleEmptyAllZero(t *testing.T) {
	db, svc := qaNewTeamServiceDB(t)

	// Single-member team scoring 42.
	single, _ := qaNewTeam(t, db, "SINGLE", "QA-SINGLE", 42)

	// Empty team (no members at all).
	empty := &model.Team{Name: "EMPTY", Type: "FREE", Status: "ACTIVE", InviteCode: "QA-EMPTY-ONLY"}
	require.NoError(t, db.Create(empty).Error)

	// Team whose member has NO carbon account row -> carbon score 0.
	zeroTeam, zeroCap := qaNewTeam(t, db, "ZERO", "QA-ZERO", 0)
	_ = zeroCap
	// Remove the carbon account we created for zeroTeam's captain and verify 0.
	require.NoError(t, db.Where("user_id = ?", qaFindCaptain(db, zeroTeam)).Delete(&model.CarbonAccount{}).Error)

	entries, err := svc.GetTeamLeaderboard("all", "carbon", 1000, true)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(entries), 3)

	singleScore, ok := qaCarbonScoreOf(entries, single)
	require.True(t, ok)
	assert.Equal(t, 42.0, singleScore, "single-member team score = 42")

	emptyScore, ok := qaCarbonScoreOf(entries, empty.ID)
	require.True(t, ok)
	assert.Equal(t, 0.0, emptyScore, "empty team scores 0")

	zeroScore, ok := qaCarbonScoreOf(entries, zeroTeam)
	require.True(t, ok)
	assert.Equal(t, 0.0, zeroScore, "team with member but no carbon account scores 0 (no crash)")

	// Empty team must be at the tail (score 0 <= every positive-scored team).
	emptyIdx := -1
	singleIdx := -1
	for i, e := range entries {
		if e.TeamID == empty.ID {
			emptyIdx = i
		}
		if e.TeamID == single {
			singleIdx = i
		}
	}
	require.GreaterOrEqual(t, emptyIdx, 0)
	require.GreaterOrEqual(t, singleIdx, 0)
	assert.Greater(t, emptyIdx, singleIdx, "empty team (score 0) ranks after positive team")

	// The trailing segment of the board (after the positive team) must be all
	// zero-scored teams; the empty team is part of that tail.
	for i := singleIdx + 1; i < len(entries); i++ {
		assert.Equal(t, 0.0, entries[i].TotalCarbonReductionKg, "entries after the positive team are zero-scored (tail)")
	}
	// The very last row is itself a zero-scored team (board does not crash on zeros).
	assert.Equal(t, 0.0, entries[len(entries)-1].TotalCarbonReductionKg, "last entry is zero-scored")
}

// TestQALimitClamping: limit beyond total, limit<=0 defaults, and negative limit.
func TestQALimitClamping(t *testing.T) {
	db, svc := qaNewTeamServiceDB(t)
	for i := 0; i < 5; i++ {
		qaNewTeam(t, db, fmt.Sprintf("LIM%d", i), fmt.Sprintf("QA-LIM-%d", i), float64((5-i)*10))
	}

	// limit larger than total -> entire ranking returned.
	big, err := svc.GetTeamLeaderboard("all", "carbon", 1000, true)
	require.NoError(t, err)
	assert.Len(t, big, 5, "limit > total returns all")

	// limit = 0 -> defaults to 50 -> returns all (5).
	zero, err := svc.GetTeamLeaderboard("all", "carbon", 0, true)
	require.NoError(t, err)
	assert.Len(t, zero, 5, "limit 0 defaults to 50 (all 5)")

	// negative limit -> defaults to 50 -> returns all.
	neg, err := svc.GetTeamLeaderboard("all", "carbon", -3, true)
	require.NoError(t, err)
	assert.Len(t, neg, 5, "negative limit defaults to 50 (all 5)")

	// explicit small limit clamps the slice.
	small, err := svc.GetTeamLeaderboard("all", "carbon", 2, true)
	require.NoError(t, err)
	assert.Len(t, small, 2, "explicit limit honored")
	assert.Equal(t, 1, small[0].Rank, "top rank preserved after clamp")
}
