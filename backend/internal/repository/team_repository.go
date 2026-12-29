package repository

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/domain/engagement"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/pkg/errcode"

	"gorm.io/gorm"
)

// TeamAggRow is a single aggregated team ranking row produced by the team
// leaderboard aggregation queries (see docs/R11-team-leaderboard-ARCHITECTURE.md
// §3.2). It is the single source of truth for team scores — service/handler
// layers must NEVER recompute these aggregates. OrgID carries the team's
// organization (nullable) so the SP-3 league aggregation can GROUP BY it.
type TeamAggRow struct {
	TeamID      uint64  `json:"team_id" gorm:"column:team_id"`
	TeamName    string  `json:"team_name" gorm:"column:team_name"`
	AvatarURL   *string `json:"avatar_url" gorm:"column:avatar_url"`
	Type        string  `json:"type" gorm:"column:type"`
	OrgID       *uint64 `json:"organization_id" gorm:"column:organization_id"`
	Score       float64 `json:"score" gorm:"column:score"`
	MemberCount int     `json:"member_count" gorm:"column:member_count"`
	// DemoMemberCount 是「成员里有多少是演示账号」。团队分数等于成员贡献之和，
	// 所以这个计数足以判断榜单分数是否含演示数据，不必给 teams 表存一个静态来源列
	// （成员一变就失真；team.go 也明确聚合指标不落库）。
	DemoMemberCount int `json:"demo_member_count" gorm:"column:demo_member_count"`
}

// OrgAggRow is a single aggregated organization ranking row (SP-3). NULL org
// teams are bucketed into the pseudo-organization -1 ("未分组").
type OrgAggRow struct {
	OrgID       int64   `json:"organization_id" gorm:"column:organization_id"`
	OrgName     string  `json:"organization_name" gorm:"column:organization_name"`
	Score       float64 `json:"score" gorm:"column:score"`
	MemberCount int     `json:"member_count" gorm:"column:member_count"`
	TeamCount   int     `json:"team_count" gorm:"column:team_count"`
}

// TeamRepository owns team + membership persistence and the team leaderboard
// aggregation queries.
type TeamRepository struct {
	*BaseRepository
}

// NewTeamRepository builds a TeamRepository.
func NewTeamRepository(db *gorm.DB) *TeamRepository {
	return &TeamRepository{NewBaseRepository(db)}
}

// Create persists a new team. An empty invite code is filled with a generated
// one (reusing the user-repo generator) so every team is joinable.
func (r *TeamRepository) Create(team *model.Team) error {
	if team.InviteCode == "" {
		team.InviteCode = generateInviteCode()
	}
	if team.CreatedAt.IsZero() {
		team.CreatedAt = time.Now()
	}
	team.UpdatedAt = time.Now()
	return r.db.Create(team).Error
}

// Update applies a partial update to the team identified by id.
func (r *TeamRepository) Update(id uint64, changes map[string]interface{}) error {
	changes["updated_at"] = time.Now()
	return r.db.Model(&model.Team{}).Where("id = ?", id).Updates(changes).Error
}

// FindByID returns the team with the given primary key.
func (r *TeamRepository) FindByID(id uint64) (*model.Team, error) {
	var t model.Team
	if err := r.db.First(&t, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &t, nil
}

// FindByInviteCode returns the team matching an invite code.
func (r *TeamRepository) FindByInviteCode(code string) (*model.Team, error) {
	var t model.Team
	if err := r.db.Where("invite_code = ?", code).First(&t).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &t, nil
}

// ListAdminFilter returns paginated teams for the admin console with
// server-side keyword (name) / type / status filters, white-list sort and
// pagination (reusing the shared, injection-safe Apply helper).
func (r *TeamRepository) ListAdminFilter(q dto.ListQuery) ([]model.Team, int64, error) {
	var teams []model.Team
	var total int64

	scoped := r.db.Model(&model.Team{})
	if q.Keyword != "" {
		kw := "%" + q.Keyword + "%"
		scoped = scoped.Where("name LIKE ?", kw)
	}
	if q.Type != "" {
		scoped = scoped.Where("type = ?", q.Type)
	}
	if q.Status != "" {
		scoped = scoped.Where("status = ?", q.Status)
	}

	if err := scoped.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := Apply(scoped, q, teamAllowedSort, "created_at", "DESC").Find(&teams).Error; err != nil {
		return nil, 0, err
	}
	return teams, total, nil
}

// AddMember inserts a membership row (role defaults to "member").
func (r *TeamRepository) AddMember(teamID, userID uint64, role string) error {
	if role == "" {
		role = "member"
	}
	m := &model.TeamMember{TeamID: teamID, UserID: userID, Role: role}
	return r.db.Create(m).Error
}

// RemoveMember deletes the membership row for a user (one-team-per-user).
func (r *TeamRepository) RemoveMember(userID uint64) error {
	return r.db.Where("user_id = ?", userID).Delete(&model.TeamMember{}).Error
}

// FindMember returns the membership row for a user, or errcode.ErrNotFound.
func (r *TeamRepository) FindMember(userID uint64) (*model.TeamMember, error) {
	var m model.TeamMember
	if err := r.db.Where("user_id = ?", userID).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errcode.ErrNotFound
		}
		return nil, err
	}
	return &m, nil
}

// ListMembers returns all membership rows of a team (captain first).
func (r *TeamRepository) ListMembers(teamID uint64) ([]model.TeamMember, error) {
	var members []model.TeamMember
	err := r.db.Where("team_id = ?", teamID).
		Order("role = 'captain' DESC, joined_at ASC, id ASC").
		Find(&members).Error
	return members, err
}

// SetCaptain atomically promotes a member to captain, demotes any previous
// captain(s), and refreshes the redundant Team.CaptainUserID (Q6).
func (r *TeamRepository) SetCaptain(teamID, userID uint64) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.TeamMember{}).
			Where("team_id = ? AND user_id = ?", teamID, userID).
			Update("role", "captain").Error; err != nil {
			return err
		}
		if err := tx.Model(&model.TeamMember{}).
			Where("team_id = ? AND user_id <> ? AND role = ?", teamID, userID, "captain").
			Update("role", "member").Error; err != nil {
			return err
		}
		return tx.Model(&model.Team{}).Where("id = ?", teamID).Update("captain_user_id", userID).Error
	})
}

// CountMembers returns the number of members in a team.
func (r *TeamRepository) CountMembers(teamID uint64) (int, error) {
	var count int64
	err := r.db.Model(&model.TeamMember{}).Where("team_id = ?", teamID).Count(&count).Error
	return int(count), err
}

// buildAggQuery assembles the SELECT + JOIN + WHERE(status) clauses for a team
// aggregation, parameterized entirely by `?` placeholders (no string-built
// column names — injection safe). The caller adds GROUP BY / ORDER BY / LIMIT
// (or the id IN filter for AggregateForTeams).
//
// Aggregation口径 (Q3):
//   - carbon total  : SUM(carbon_accounts.total_carbon_reduction_kg)
//   - carbon window : SUM(recycling_orders.carbon_reduction_kg WHERE VERIFIED & verified_at IN 窗)
//   - points total  : SUM(users.points_balance)
//   - points window : SUM(points_transactions.amount WHERE EARN & created_at IN 窗)
func (r *TeamRepository) buildAggQuery(scope, metric string, start, end time.Time) *gorm.DB {
	hasWindow := scope != "all"
	sel := "t.id AS team_id, t.name AS team_name, t.avatar_url, t.type, t.organization_id, COUNT(DISTINCT tm.user_id) AS member_count"
	q := r.db.Table("teams t").Where("t.status = ?", "ACTIVE").
		Joins("LEFT JOIN team_members tm ON tm.team_id = t.id")

	switch {
	case metric == "carbon" && !hasWindow:
		sel += ", COALESCE(SUM(ca.total_carbon_reduction_kg), 0) AS score"
		q = q.Joins("LEFT JOIN carbon_accounts ca ON ca.user_id = tm.user_id")
	case metric == "carbon" && hasWindow:
		sel += ", COALESCE(SUM(ro.carbon_reduction_kg), 0) AS score"
		q = q.Joins("LEFT JOIN recycling_orders ro ON ro.user_id = tm.user_id AND ro.status = ? AND ro.verified_at >= ? AND ro.verified_at <= ?", "VERIFIED", start, end)
	case metric == "points" && !hasWindow:
		sel += ", COALESCE(SUM(u.points_balance), 0) AS score"
	default: // points + window
		sel += ", COALESCE(SUM(pt.amount), 0) AS score"
		q = q.Joins("LEFT JOIN points_transactions pt ON pt.user_id = tm.user_id AND pt.type = ? AND pt.created_at >= ? AND pt.created_at <= ?", "EARN", start, end)
	}

	// 四种口径都要知道「这队的分是不是演示分」，所以 users 挂在这里统一 JOIN 一次，
	// 各分支不再各自 JOIN（同一别名重复 JOIN 会直接报错）。
	// 一个成员在 JOIN 后仍只占一行（carbon_accounts.user_id / users.id 都是唯一键），
	// 所以这个 CASE 计数与成员数同口径，不会因 score 的 SUM 被重复放大。
	sel += ", COALESCE(SUM(CASE WHEN COALESCE(u.data_source, 'REAL') = 'DEMO' THEN 1 ELSE 0 END), 0) AS demo_member_count"
	return q.Select(sel).Joins("LEFT JOIN users u ON u.id = tm.user_id")
}

// TeamAggRows returns the team ranking for the given scope/metric, ordered by
// the deterministic tie-break (score DESC, created_at ASC, id ASC). limit caps
// the result size.
func (r *TeamRepository) TeamAggRows(scope, metric string, start, end time.Time, limit int) ([]TeamAggRow, error) {
	var rows []TeamAggRow
	q := r.buildAggQuery(scope, metric, start, end)
	err := q.Group("t.id, t.name, t.avatar_url, t.type").
		Order("score DESC, t.created_at ASC, t.id ASC").
		Limit(limit).
		Scan(&rows).Error
	return rows, err
}

// AggregateForTeams returns the same aggregation restricted to the given team
// ids (used by the admin list to decorate the current page). Returns an empty
// map (no error) when ids is empty.
func (r *TeamRepository) AggregateForTeams(ids []uint64, scope, metric string, start, end time.Time) (map[uint64]TeamAggRow, error) {
	out := make(map[uint64]TeamAggRow)
	if len(ids) == 0 {
		return out, nil
	}
	var rows []TeamAggRow
	q := r.buildAggQuery(scope, metric, start, end).Where("t.id IN ?", ids)
	err := q.Group("t.id, t.name, t.avatar_url, t.type, t.organization_id").
		Order("score DESC, t.created_at ASC, t.id ASC").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.TeamID] = row
	}
	return out, nil
}

// OrgAggRows returns the organization-level league aggregation (SP-3). Reuses
// buildAggQuery's JOIN/score logic so the org league shares the exact same
// score 口径 as the team leaderboard (single source of truth, Q5).
//
// 只有真正归属某个组织的队伍才参与组织榜。此前的实现把 organization_id IS NULL
// 的队伍折叠成伪组织 -1 /「未分组」，再给它排名次——三支互不相干的队伍被当成
// 一个「组织」颁了冠军，C 端跨校联赛页因此出现「#1 未分组 · 成员 8 · 团队 3」。
// 那不是「空榜」，是假榜：既没有校名，也没有可比性。无组织的队伍要看排名请走
// /leaderboard/team（队伍维度），两个维度的口径都由 buildAggQuery 保证一致。
func (r *TeamRepository) OrgAggRows(scope, metric string, start, end time.Time, limit int) ([]OrgAggRow, error) {
	hasWindow := scope != "all"
	sel := "t.organization_id AS organization_id, " +
		"o.name AS organization_name, " +
		"COUNT(DISTINCT tm.user_id) AS member_count, " +
		"COUNT(DISTINCT t.id) AS team_count"

	q := r.db.Table("teams t").
		Where("t.status = ?", "ACTIVE").
		// 无组织的队伍不进组织榜（否则会被折叠成一个伪组织拿冠军）。
		Where("t.organization_id IS NOT NULL")

	switch {
	case metric == "carbon" && !hasWindow:
		sel += ", COALESCE(SUM(ca.total_carbon_reduction_kg), 0) AS score"
		q = q.Select(sel).
			Joins("LEFT JOIN team_members tm ON tm.team_id = t.id").
			Joins("LEFT JOIN carbon_accounts ca ON ca.user_id = tm.user_id").
			Joins("LEFT JOIN organizations o ON o.id = t.organization_id")
	case metric == "carbon" && hasWindow:
		sel += ", COALESCE(SUM(ro.carbon_reduction_kg), 0) AS score"
		q = q.Select(sel).
			Joins("LEFT JOIN team_members tm ON tm.team_id = t.id").
			Joins("LEFT JOIN recycling_orders ro ON ro.user_id = tm.user_id AND ro.status = ? AND ro.verified_at >= ? AND ro.verified_at <= ?", "VERIFIED", start, end).
			Joins("LEFT JOIN organizations o ON o.id = t.organization_id")
	case metric == "points" && !hasWindow:
		sel += ", COALESCE(SUM(u.points_balance), 0) AS score"
		q = q.Select(sel).
			Joins("LEFT JOIN team_members tm ON tm.team_id = t.id").
			Joins("LEFT JOIN users u ON u.id = tm.user_id").
			Joins("LEFT JOIN organizations o ON o.id = t.organization_id")
	default: // points + window
		sel += ", COALESCE(SUM(pt.amount), 0) AS score"
		q = q.Select(sel).
			Joins("LEFT JOIN team_members tm ON tm.team_id = t.id").
			Joins("LEFT JOIN points_transactions pt ON pt.user_id = tm.user_id AND pt.type = ? AND pt.created_at >= ? AND pt.created_at <= ?", "EARN", start, end).
			Joins("LEFT JOIN organizations o ON o.id = t.organization_id")
	}

	var rows []OrgAggRow
	err := q.Group("t.organization_id, o.name").
		Order("score DESC, organization_name ASC, organization_id ASC").
		Limit(limit).
		Scan(&rows).Error
	return rows, err
}

// ListByOrganization returns the teams belonging to a given organization.
func (r *TeamRepository) ListByOrganization(orgID uint64) ([]model.Team, error) {
	var teams []model.Team
	err := r.db.Where("organization_id = ?", orgID).Order("created_at ASC, id ASC").Find(&teams).Error
	return teams, err
}

// MemberContributionRow is one team member's verified-recycling fact for a goal
// window (F4). It is the read-side aggregation the team service hands to the
// pure engagement.EvaluateTeamGoal: RecycledKg is the SUM of the member's
// verified recycling-order weights, VerifiedCount is the number of their
// verified recycles, and Active is the participation flag (verified count > 0).
// All three 口径 come from a single source — recycling_orders WHERE status =
// VERIFIED within [start, end] — so the team goal and the team leaderboard
// never diverge (same Q5 single-source-of-truth invariant).
type MemberContributionRow struct {
	UserID        uint64  `json:"user_id"`
	RecycledKg    float64 `json:"recycled_kg"`
	VerifiedCount int64   `json:"verified_count"`
	Active        bool    `json:"active"`
}

// TeamMemberContributions returns every member of the team (including dormant
// members who recorded zero verified recycles, so the participation
// denominator is the full headcount) plus their verified-recycling aggregates
// for the window. start.IsZero() && end.IsZero() means "no window" (all-time),
// matching the rest of the team aggregation 口径.
func (r *TeamRepository) TeamMemberContributions(teamID uint64, start, end time.Time) ([]MemberContributionRow, error) {
	members, err := r.ListMembers(teamID)
	if err != nil {
		return nil, err
	}
	// One pass per team (teams are small), keyed by user. LEFT-JOIN verified
	// recycling orders for the window, grouped to (user, SUM(weight), COUNT).
	userIDs := make([]uint64, 0, len(members))
	memberSet := make(map[uint64]bool, len(members))
	for _, m := range members {
		userIDs = append(userIDs, m.UserID)
		memberSet[m.UserID] = true
	}

	// A single pass: aggregate each member's verified recycling for the window,
	// grouped to (user, SUM(weight), COUNT). Members with no verified recycles
	// are dormant — still returned with zero values so the participation
	// denominator is the full headcount.
	kgBy := map[uint64]float64{}
	cntBy := map[uint64]int64{}
	if len(userIDs) > 0 {
		var recs []struct {
			UserID      uint64
			RecycledKg  float64
			VerifiedCnt int64
		}
		q := r.db.Table("recycling_orders ro").
			Where("ro.status = ?", "VERIFIED").
			Where("ro.user_id IN ?", userIDs)
		if !(start.IsZero() && end.IsZero()) {
			q = q.Where("ro.verified_at >= ? AND ro.verified_at <= ?", start, end)
		}
		err := q.Select("ro.user_id, COALESCE(SUM(ro.weight_kg),0) AS recycled_kg, COUNT(*) AS verified_cnt").
			Group("ro.user_id").
			Scan(&recs).Error
		if err != nil {
			return nil, err
		}
		for _, row := range recs {
			if memberSet[row.UserID] {
				kgBy[row.UserID] = row.RecycledKg
				cntBy[row.UserID] = row.VerifiedCnt
			}
		}
	}

	out := make([]MemberContributionRow, 0, len(members))
	for _, m := range members {
		active := kgBy[m.UserID] > 0 || cntBy[m.UserID] > 0
		out = append(out, MemberContributionRow{
			UserID:        m.UserID,
			RecycledKg:    kgBy[m.UserID],
			VerifiedCount: cntBy[m.UserID],
			Active:        active,
		})
	}
	// No members: out is empty — the pure evaluator treats this as empty
	// progress, not an error (the team page must never hard-fail).
	return out, nil
}

// seasonKey is the SysConfig key holding the current team season JSON (Q4).
const seasonKey = "team:season"

// GetSeason reads the current team season. Returns (nil, nil) when unset.
func (r *TeamRepository) GetSeason() (*model.TeamSeason, error) {
	var cfg model.SysConfig
	err := r.db.Where("config_key = ?", seasonKey).First(&cfg).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	var season model.TeamSeason
	if err := json.Unmarshal([]byte(cfg.ConfigValue), &season); err != nil {
		return nil, err
	}
	return &season, nil
}

// SetSeason upserts the current team season JSON.
func (r *TeamRepository) SetSeason(s *model.TeamSeason) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	var count int64
	r.db.Model(&model.SysConfig{}).Where("config_key = ?", seasonKey).Count(&count)
	if count > 0 {
		return r.db.Model(&model.SysConfig{}).
			Where("config_key = ?", seasonKey).
			UpdateColumn("config_value", string(b)).Error
	}
	return r.db.Create(&model.SysConfig{
		ConfigKey:   seasonKey,
		ConfigValue: string(b),
		ConfigType:  "JSON",
		Description: "当前生效团队赛季",
	}).Error
}

// goalKey is the SysConfig key holding the current operator-set team goal JSON
// (F4). Like the season it is a single operator-configured record, not a
// high-churn table.
const goalKey = "team:goal"

// GetTeamGoalSpec reads the current operator-set team goal spec. Returns
// (nil, nil) when unset — the team goal must never block the team page.
func (r *TeamRepository) GetTeamGoalSpec() (*engagement.TeamGoalSpec, error) {
	var cfg model.SysConfig
	err := r.db.Where("config_key = ?", goalKey).First(&cfg).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	var spec engagement.TeamGoalSpec
	if err := json.Unmarshal([]byte(cfg.ConfigValue), &spec); err != nil {
		return nil, err
	}
	// Reject a malformed spec at the boundary so an invalid goal never reaches
	// the pure evaluator (fail-closed, mirrors NewTeamGoal's construction guard).
	validated, verr := engagement.NewTeamGoal(spec)
	if verr != nil {
		return nil, verr
	}
	return &validated, nil
}

// ReadUnlockedTiers returns the set of tier names the team has already cleared
// for the goal, as a set (tier -> true) so the pure EvaluateTeamGoal can report
// a MILESTONE only on the FIRST crossing. Returns an empty (non-nil) set when
// no ledger row exists yet — a fresh goal has nothing unlocked. A read failure
// degrades to the empty set (the team goal must never block the team page);
// the caller still checks the returned error to distinguish "no ledger" from
// "could not read" (facts over claims).
func (r *TeamRepository) ReadUnlockedTiers(goalID string) (map[string]bool, error) {
	set := map[string]bool{}
	var rec model.TeamGoalRecord
	err := r.db.Where("goal_id = ?", goalID).First(&rec).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return set, nil
		}
		return set, err
	}
	tiers, uerr := rec.UnlockedTiers()
	if uerr != nil {
		// Malformed ledger: degrade to empty (no re-fire), report the parse
		// error so a monitoring path can flag it without crashing the page.
		return set, uerr
	}
	for _, t := range tiers {
		set[t] = true
	}
	return set, nil
}

// RecordUnlockedTiers upserts the goal's unlocked-tier ledger to the given
// set. Used after a first-crossing milestone fires so the next read does not
// re-fire the same milestone (the "first crossing" rule, made idempotent by
// this durable ledger). Empty set is valid (clears the ledger, e.g. when a
// goal is replaced).
func (r *TeamRepository) RecordUnlockedTiers(goalID string, tiers []string) error {
	rec := model.TeamGoalRecord{GoalID: goalID}
	if err := rec.SetUnlockedTiers(tiers); err != nil {
		return err
	}
	return r.db.Save(&rec).Error
}
