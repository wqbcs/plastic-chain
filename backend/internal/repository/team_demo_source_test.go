package repository

// 团队榜的「这队的分是不是演示分」：按成员来源派生，不给 teams 表加静态列。
// 这一组用例钉住派生口径本身 —— 一旦哪天有人把 users JOIN 写回某个分支里、
// 或把 CASE 挪到 SUM(score) 里面，分数与成员数会被行翻倍，这里就会红。

import (
	"fmt"
	"testing"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// seedTeamUser 建一个带来源标记的用户并加进团队。
func seedTeamUser(t *testing.T, db *gorm.DB, idx int, source string) uint64 {
	t.Helper()
	u := &model.User{
		OpenID:     fmt.Sprintf("demo-team-u-%d", idx),
		Nickname:   fmt.Sprintf("队员%d", idx),
		InviteCode: fmt.Sprintf("DT-UINV-%d", idx),
		Status:     "ACTIVE",
		DataSource: source,
	}
	require.NoError(t, db.Create(u).Error)
	return u.ID
}

// TestTeamAggRows_TracksDemoMembers - 全 DEMO 成员的团队应被数出「全员演示」。
func TestTeamAggRows_TracksDemoMembers(t *testing.T) {
	db := qaNewTeamDB(t)
	repo := NewTeamRepository(db)
	base := time.Now().Add(-72 * time.Hour)

	teamID := qaNewTeam(t, db, "环工2301班", "DT-TEAM-01", base)
	u1 := seedTeamUser(t, db, 1, model.DataSourceDemo)
	u2 := seedTeamUser(t, db, 2, model.DataSourceDemo)
	qaAddMember(t, db, teamID, u1, "captain")
	qaAddMember(t, db, teamID, u2, "member")
	qaSetCarbon(t, db, u1, 10)
	qaSetCarbon(t, db, u2, 5)

	rows, err := repo.TeamAggRows("all", "carbon", time.Time{}, time.Time{}, 10)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, 2, rows[0].MemberCount, "成员数不能被 demo 计数放大")
	assert.InDelta(t, 15.0, rows[0].Score, 0.001, "分数仍是成员贡献之和")
	assert.Equal(t, 2, rows[0].DemoMemberCount)
}

// TestTeamAggRows_MixedTeamCountsRealMembers - 真实成员的团队 demo 计数为 0，
// 混合团队只数出那一个演示成员（据此判定不是「整队演示」）。
func TestTeamAggRows_MixedTeamCountsRealMembers(t *testing.T) {
	db := qaNewTeamDB(t)
	repo := NewTeamRepository(db)
	base := time.Now().Add(-48 * time.Hour)

	realTeam := qaNewTeam(t, db, "绿源回收社", "DT-TEAM-02", base)
	r1 := seedTeamUser(t, db, 3, model.DataSourceReal)
	r2 := seedTeamUser(t, db, 4, "")
	qaAddMember(t, db, realTeam, r1, "captain")
	qaAddMember(t, db, realTeam, r2, "member")
	qaSetCarbon(t, db, r1, 3)

	mixed := qaNewTeam(t, db, "6号楼402", "DT-TEAM-03", base.Add(time.Hour))
	m1 := seedTeamUser(t, db, 5, model.DataSourceDemo)
	m2 := seedTeamUser(t, db, 6, model.DataSourceReal)
	qaAddMember(t, db, mixed, m1, "captain")
	qaAddMember(t, db, mixed, m2, "member")

	rows, err := repo.TeamAggRows("all", "carbon", time.Time{}, time.Time{}, 10)
	require.NoError(t, err)

	byTeam := map[uint64]TeamAggRow{}
	for _, r := range rows {
		byTeam[r.TeamID] = r
	}
	assert.Equal(t, 0, byTeam[realTeam].DemoMemberCount, "空 data_source 按 REAL 算")
	assert.Equal(t, 1, byTeam[mixed].DemoMemberCount, "混合队只数演示的那一个")
	assert.Equal(t, 2, byTeam[mixed].MemberCount)
}
