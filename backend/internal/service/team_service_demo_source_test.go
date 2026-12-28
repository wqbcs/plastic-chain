package service

// 团队榜的 DataSource 标记：只标「整队都是演示账号」，前端据此决定要不要加说明。
// 与个人榜（LeaderboardEntry.DataSource）同一套口径，只是判定依据是成员构成而不是团队行。

import (
	"fmt"
	"testing"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func seedTeamSourceUser(t *testing.T, db *gorm.DB, idx int, source string, carbon float64) uint64 {
	t.Helper()
	u := &model.User{
		OpenID:     fmt.Sprintf("svc-team-u-%d", idx),
		Nickname:   fmt.Sprintf("SVC队员%d", idx),
		InviteCode: fmt.Sprintf("SVC-UINV-%d", idx),
		Status:     "ACTIVE",
		DataSource: source,
	}
	require.NoError(t, db.Create(u).Error)
	require.NoError(t, db.Create(&model.CarbonAccount{UserID: u.ID, TotalCarbonReductionKg: carbon}).Error)
	return u.ID
}

func seedTeamWithMembers(t *testing.T, db *gorm.DB, name, inviteCode string, memberIDs []uint64) uint64 {
	t.Helper()
	team := &model.Team{
		Name:          name,
		Type:          "FREE",
		Status:        "ACTIVE",
		CaptainUserID: memberIDs[0],
		InviteCode:    inviteCode,
		CreatedAt:     time.Now().Add(-24 * time.Hour),
	}
	require.NoError(t, db.Create(team).Error)
	for i, uid := range memberIDs {
		role := "member"
		if i == 0 {
			role = "captain"
		}
		require.NoError(t, db.Create(&model.TeamMember{TeamID: team.ID, UserID: uid, Role: role}).Error)
	}
	return team.ID
}

// TestGetTeamLeaderboard_DemoFlagOnlyWhenWholeTeamIsDemo 钉住判定边界：
// 全演示 → DEMO；全真实 / 混合 → 不标。
func TestGetTeamLeaderboard_DemoFlagOnlyWhenWholeTeamIsDemo(t *testing.T) {
	db, svc := newTeamServiceDB(t)

	demoA := seedTeamSourceUser(t, db, 1, model.DataSourceDemo, 12)
	demoB := seedTeamSourceUser(t, db, 2, model.DataSourceDemo, 8)
	demoTeam := seedTeamWithMembers(t, db, "环工2301班", "SVC-TEAM-01", []uint64{demoA, demoB})

	realA := seedTeamSourceUser(t, db, 3, model.DataSourceReal, 20)
	realB := seedTeamSourceUser(t, db, 4, "", 4)
	realTeam := seedTeamWithMembers(t, db, "绿源回收社", "SVC-TEAM-02", []uint64{realA, realB})

	mixedDemo := seedTeamSourceUser(t, db, 5, model.DataSourceDemo, 6)
	mixedReal := seedTeamSourceUser(t, db, 6, model.DataSourceReal, 3)
	mixedTeam := seedTeamWithMembers(t, db, "6号楼402", "SVC-TEAM-03", []uint64{mixedDemo, mixedReal})

	entries, err := svc.GetTeamLeaderboard("all", "carbon", 10, true)
	require.NoError(t, err)
	require.Len(t, entries, 3)

	byID := map[uint64]TeamLeaderboardEntry{}
	for _, e := range entries {
		byID[e.TeamID] = e
	}
	assert.Equal(t, "DEMO", byID[demoTeam].DataSource, "整队演示账号 -> DEMO")
	assert.Equal(t, "", byID[realTeam].DataSource, "空 data_source 按 REAL 算，不该标")
	assert.Equal(t, "", byID[mixedTeam].DataSource, "混合团队不标，避免误伤真实成员的贡献")

	// 分数口径不受影响：仍是成员贡献之和（20+4 的队排第一）。
	assert.InDelta(t, 24.0, byID[realTeam].TotalCarbonReductionKg, 0.001)
	assert.InDelta(t, 20.0, byID[demoTeam].TotalCarbonReductionKg, 0.001)
	assert.Equal(t, 2, byID[demoTeam].MemberCount, "成员数不能被 demo 计数放大")
}
