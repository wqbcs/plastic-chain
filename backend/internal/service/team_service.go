package service

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/plastic-chain/backend/internal/dto"
	"github.com/plastic-chain/backend/internal/domain/engagement"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/errcode"
)

// ===== Response / DTO types =====

// TeamLeaderboardEntry is a single ranked team row in the team leaderboard.
type TeamLeaderboardEntry struct {
	Rank                   int     `json:"rank"`
	TeamID                 uint64  `json:"team_id"`
	TeamName               string  `json:"team_name"`
	AvatarURL              *string `json:"avatar_url"`
	Tier                   string  `json:"tier"` // S/A/B/C/D
	TotalCarbonReductionKg float64 `json:"total_carbon_reduction_kg"`
	TotalPoints            float64 `json:"total_points"`
	MemberCount            int     `json:"member_count"`
	DeltaVsPrev            float64 `json:"delta_vs_prev"`
	// DataSource 为 "DEMO" 时表示这一队的分数全部来自演示账号，前端据此加一句说明。
	// 只标「整队都是演示」：混合团队的分里既有真也有假，标 DEMO 会误伤真实成员的贡献，
	// 不标又会漏说明，故这种形态暂时不在此列（当前演示库不存在混合团队）。
	DataSource string `json:"data_source,omitempty"`
}

// TeamMemberEntry is a single ranked member inside a team (team detail / 队内个人排名).
type TeamMemberEntry struct {
	Rank              int        `json:"rank"`
	UserID            uint64     `json:"user_id"`
	Nickname          string     `json:"nickname"`
	AvatarURL         string     `json:"avatar_url"`
	CarbonReductionKg float64    `json:"carbon_reduction_kg"`
	IsCaptain         bool       `json:"is_captain"`
	IsCurrentUser     bool       `json:"is_current_user"`
	Improved          bool       `json:"improved"` // P1-3 扩展点，R11 默认 false
	JoinedAt          *time.Time `json:"joined_at,omitempty"`
}

// TeamMemberList is the payload for GET /teams/:id/members.
type TeamMemberList struct {
	TeamID  uint64            `json:"team_id"`
	Members []TeamMemberEntry `json:"members"`
}

// MyTeamResponse is the payload for GET /teams/mine.
type MyTeamResponse struct {
	TeamID        uint64                `json:"team_id"`
	Entry         *TeamLeaderboardEntry `json:"entry"`
	CaptainUserID uint64                `json:"captain_user_id"`
	Role          string                `json:"role"`
}

// TeamAdminRow is a single row in the admin team-management list.
type TeamAdminRow struct {
	ID                     uint64  `json:"id"`
	Name                   string  `json:"name"`
	Type                   string  `json:"type"`
	CaptainUserID          uint64  `json:"captain_user_id"`
	CaptainName            string  `json:"captain_name"`
	MemberCount            int     `json:"member_count"`
	TotalCarbonReductionKg float64 `json:"total_carbon_reduction_kg"`
	Tier                   string  `json:"tier"`
	SeasonScore            float64 `json:"season_score"`
	Status                 string  `json:"status"`
}

// TeamGoalView is the payload for GET /teams/:id/goal (F4). It is the pure
// team-goal decision (engagement.TeamGoalProgress) decorated with the team
// context the 履历 team page renders. Configured=false marks the nil-safe
// "no operator goal set" state so the page stays available (the team goal
// must never hard-fail the team page).
type TeamGoalView struct {
	TeamID      uint64               `json:"team_id"`
	Configured  bool                 `json:"configured"`
	Goal        *engagement.TeamGoalSpec `json:"goal,omitempty"`
	Progress    *engagement.TeamGoalProgress `json:"progress,omitempty"`
}

// ===== Process-internal cache (Q5, no external dependency) =====

type cacheItem struct {
	val      any
	expireAt time.Time
}

type teamCache struct {
	mu sync.RWMutex
	m  map[string]*cacheItem
}

// GetOrComputeTeams returns the cached team ranking for key, recomputing (under
// a write lock to avoid thundering-herd recomputation) when missing/expired/forced.
func (c *teamCache) GetOrComputeTeams(key string, ttl time.Duration, force bool, compute func() ([]TeamLeaderboardEntry, error)) ([]TeamLeaderboardEntry, error) {
	if !force {
		c.mu.RLock()
		it, ok := c.m[key]
		c.mu.RUnlock()
		if ok && time.Now().Before(it.expireAt) {
			return it.val.([]TeamLeaderboardEntry), nil
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if it, ok := c.m[key]; ok && !force && time.Now().Before(it.expireAt) {
		return it.val.([]TeamLeaderboardEntry), nil
	}
	v, err := compute()
	if err != nil {
		return nil, err
	}
	c.m[key] = &cacheItem{val: v, expireAt: time.Now().Add(ttl)}
	return v, nil
}

// GetOrComputeLeague returns the cached league (organization / org-teams)
// ranking for key, same caching semantics as GetOrComputeTeams (Q5).
func (c *teamCache) GetOrComputeLeague(key string, ttl time.Duration, force bool, compute func() ([]LeagueEntry, error)) ([]LeagueEntry, error) {
	if !force {
		c.mu.RLock()
		it, ok := c.m[key]
		c.mu.RUnlock()
		if ok && time.Now().Before(it.expireAt) {
			return it.val.([]LeagueEntry), nil
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if it, ok := c.m[key]; ok && !force && time.Now().Before(it.expireAt) {
		return it.val.([]LeagueEntry), nil
	}
	v, err := compute()
	if err != nil {
		return nil, err
	}
	c.m[key] = &cacheItem{val: v, expireAt: time.Now().Add(ttl)}
	return v, nil
}

// InvalidatePrefix drops every cached entry whose key starts with prefix
// (used when membership / status changes invalidate all scopes/metrics).
func (c *teamCache) InvalidatePrefix(prefix string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.m {
		if strings.HasPrefix(k, prefix) {
			delete(c.m, k)
		}
	}
}

// ===== Service interface =====

// TeamService ranks teams by an aggregated metric, manages teams and membership.
type TeamService interface {
	GetTeamLeaderboard(scope, metric string, limit int, force bool) ([]TeamLeaderboardEntry, error)
	GetMyTeam(userID uint64) (*MyTeamResponse, error)
	GetTeamMembers(teamID, currentUserID uint64) (*TeamMemberList, error)
	JoinByInviteCode(userID uint64, code string) (*model.Team, error)
	CreateTeam(name, typ string, captainUserID uint64, inviteCode string) (*model.Team, error)
	UpdateTeam(id uint64, changes map[string]interface{}) error
	DeactivateTeam(id uint64) error
	SetCaptain(teamID, userID uint64) error
	RemoveMember(teamID, userID uint64) error
	ListAdminTeams(q dto.ListQuery) ([]TeamAdminRow, int64, error)
	TierOf(rank, total int) string
	GetTeam(id uint64) (*model.Team, error)
	// GetLeagueLeaderboard returns the cross-organization league ranking (SP-3).
	//   - orgID == nil  -> organization-level league (OrgAggRows), key "league:<scope>:<metric>"
	//   - orgID given   -> teams inside that organization (钻取), key "orgteam:<orgID>:<scope>:<metric>"
	GetLeagueLeaderboard(orgID *uint64, scope, metric string, limit int, force bool) (*LeagueResult, error)
	// InvalidateLeaderboards drops the cached rankings so the next read
	// recomputes; called after a recycling verification (FE-1).
	InvalidateLeaderboards()
	// GetTeamGoalView returns the team's current operator-set collective goal
	// and its progress decision (F4). Nil-safe: when no goal is configured it
	// returns Configured=false with a nil progress (the team page stays up).
	GetTeamGoalView(teamID uint64) (*TeamGoalView, error)
}

type teamService struct {
	teamRepo   *repository.TeamRepository
	userRepo   *repository.UserRepository
	carbonRepo *repository.CarbonRepository
	pointsRepo *repository.PointsTransactionRepository
	cache      *teamCache
}

// NewTeamService builds a TeamService with its repository dependencies.
func NewTeamService(
	teamRepo *repository.TeamRepository,
	userRepo *repository.UserRepository,
	carbonRepo *repository.CarbonRepository,
	pointsRepo *repository.PointsTransactionRepository,
) TeamService {
	return &teamService{
		teamRepo:   teamRepo,
		userRepo:   userRepo,
		carbonRepo: carbonRepo,
		pointsRepo: pointsRepo,
		cache:      &teamCache{m: make(map[string]*cacheItem)},
	}
}

// resolveWindow returns the [start, end] time window for a scope (Q4):
//   - all    -> zero window (no filtering)
//   - week   -> Monday 00:00 local .. now
//   - month  -> 1st of month 00:00 .. now
//   - season -> SysConfig team:season window; nil season degrades to all (zero window)
func (s *teamService) resolveWindow(scope string) (time.Time, time.Time, error) {
	now := time.Now()
	switch scope {
	case "all":
		return time.Time{}, time.Time{}, nil
	case "week":
		return startOfWeek(now), now, nil
	case "month":
		return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()), now, nil
	case "season":
		season, err := s.teamRepo.GetSeason()
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
		if season == nil {
			return time.Time{}, time.Time{}, nil
		}
		return season.StartAt, season.EndAt, nil
	default:
		return time.Time{}, time.Time{}, nil
	}
}

func startOfWeek(now time.Time) time.Time {
	offset := (int(now.Weekday()) + 6) % 7 // Monday as first day
	start := now.AddDate(0, 0, -offset)
	return time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, now.Location())
}

// TierOf maps a 1-based rank to a percentile tier (P0-5):
// S=top5%, A=5–20%, B=20–50%, C=50–80%, D=rest. total=0 -> all D.
func (s *teamService) TierOf(rank, total int) string {
	if total <= 0 {
		return "D"
	}
	switch {
	case rank <= int(math.Ceil(0.05*float64(total))):
		return "S"
	case rank <= int(math.Ceil(0.20*float64(total))):
		return "A"
	case rank <= int(math.Ceil(0.50*float64(total))):
		return "B"
	case rank <= int(math.Ceil(0.80*float64(total))):
		return "C"
	default:
		return "D"
	}
}

// assembleEntries converts aggregated rows into ranked entries, assigning rank,
// tier and delta-vs-previous (entries are already ordered by the deterministic
// tie-break from the repository).
func (s *teamService) assembleEntries(rows []repository.TeamAggRow, metric string) []TeamLeaderboardEntry {
	total := len(rows)
	entries := make([]TeamLeaderboardEntry, 0, total)
	prevScore := 0.0
	for i, row := range rows {
		e := TeamLeaderboardEntry{
			Rank:        i + 1,
			TeamID:      row.TeamID,
			TeamName:    row.TeamName,
			AvatarURL:   row.AvatarURL,
			MemberCount: row.MemberCount,
			Tier:        s.TierOf(i+1, total),
		}
		if row.MemberCount > 0 && row.DemoMemberCount >= row.MemberCount {
			e.DataSource = "DEMO"
		}
		if metric == "carbon" {
			e.TotalCarbonReductionKg = row.Score
		} else {
			e.TotalPoints = row.Score
		}
		if i > 0 {
			e.DeltaVsPrev = prevScore - row.Score
		}
		prevScore = row.Score
		entries = append(entries, e)
	}
	return entries
}

// GetTeamLeaderboard returns the (optionally force-refreshed) team ranking for
// scope/metric, sliced to limit. The full ranking is cached (key scope:metric,
// TTL 5min) and reused for Tier/Delta/MyTeam.
func (s *teamService) GetTeamLeaderboard(scope, metric string, limit int, force bool) ([]TeamLeaderboardEntry, error) {
	if limit <= 0 {
		limit = 50
	}
	if scope == "" {
		scope = "all"
	}
	if metric == "" {
		metric = "carbon"
	}
	switch scope {
	case "all", "week", "month", "season":
	default:
		scope = "all"
	}
	switch metric {
	case "carbon", "points":
	default:
		metric = "carbon"
	}

	key := scope + ":" + metric
	all, err := s.cache.GetOrComputeTeams(key, 5*time.Minute, force, func() ([]TeamLeaderboardEntry, error) {
		start, end, werr := s.resolveWindow(scope)
		if werr != nil {
			return nil, werr
		}
		// season scope with no configured season degrades to a window-less "all"
		aggScope := scope
		if scope == "season" && start.IsZero() && end.IsZero() {
			aggScope = "all"
		}
		rows, aerr := s.teamRepo.TeamAggRows(aggScope, metric, start, end, 1000)
		if aerr != nil {
			return nil, aerr
		}
		return s.assembleEntries(rows, metric), nil
	})
	if err != nil {
		return nil, err
	}
	if limit > len(all) {
		limit = len(all)
	}
	return all[:limit], nil
}

// GetTeam returns a single team by id (used by the handler to echo updates).
func (s *teamService) GetTeam(id uint64) (*model.Team, error) {
	return s.teamRepo.FindByID(id)
}

// LeagueEntry is a single organization-level league row (SP-3).
type LeagueEntry struct {
	Rank        int     `json:"rank"`
	OrgID       int64   `json:"organization_id"`
	OrgName     string  `json:"organization_name"`
	Tier        string  `json:"tier"` // S/A/B/C/D（按组织总数百分位）
	Score       float64 `json:"score"`
	MemberCount int     `json:"member_count"`
	TeamCount   int     `json:"team_count"`
}

// LeagueResult is the SP-3 league payload (organization list or org's teams).
type LeagueResult struct {
	Scope   string        `json:"scope"`
	Metric  string        `json:"metric"`
	OrgID   *int64        `json:"organization_id,omitempty"`
	Entries []LeagueEntry `json:"entries"`
}

// GetLeagueLeaderboard returns the cross-organization league ranking (SP-3).
// It reuses the R11 aggregation single-source-of-truth: OrgAggRows for the
// org-level league, TeamAggRows (WHERE organization_id=?) for the org drill-down.
// Both paths are cached under org-aware keys (key 带 org 维度, Q5).
func (s *teamService) GetLeagueLeaderboard(orgID *uint64, scope, metric string, limit int, force bool) (*LeagueResult, error) {
	if limit <= 0 {
		limit = 50
	}
	if scope == "" {
		scope = "all"
	}
	if metric == "" {
		metric = "carbon"
	}
	switch scope {
	case "all", "week", "month", "season":
	default:
		scope = "all"
	}
	switch metric {
	case "carbon", "points":
	default:
		metric = "carbon"
	}

	// Organization-level league.
	if orgID == nil {
		key := "league:" + scope + ":" + metric
		rows, err := s.cache.GetOrComputeLeague(key, 5*time.Minute, force, func() ([]LeagueEntry, error) {
			start, end, werr := s.resolveWindow(scope)
			if werr != nil {
				return nil, werr
			}
			aggScope := scope
			if scope == "season" && start.IsZero() && end.IsZero() {
				aggScope = "all"
			}
			oRows, aerr := s.teamRepo.OrgAggRows(aggScope, metric, start, end, 1000)
			if aerr != nil {
				return nil, aerr
			}
			total := len(oRows)
			entries := make([]LeagueEntry, 0, total)
			for i, r := range oRows {
				entries = append(entries, LeagueEntry{
					Rank:        i + 1,
					OrgID:       r.OrgID,
					OrgName:     r.OrgName,
					Tier:        s.TierOf(i+1, total),
					Score:       r.Score,
					MemberCount: r.MemberCount,
					TeamCount:   r.TeamCount,
				})
			}
			return entries, nil
		})
		if err != nil {
			return nil, err
		}
		if limit > len(rows) {
			limit = len(rows)
		}
		return &LeagueResult{Scope: scope, Metric: metric, Entries: rows[:limit]}, nil
	}

	// Org drill-down: teams within the given organization.
	oid := *orgID
	key := fmt.Sprintf("orgteam:%d:%s:%s", oid, scope, metric)
	rows, err := s.cache.GetOrComputeLeague(key, 5*time.Minute, force, func() ([]LeagueEntry, error) {
		start, end, werr := s.resolveWindow(scope)
		if werr != nil {
			return nil, werr
		}
		aggScope := scope
		if scope == "season" && start.IsZero() && end.IsZero() {
			aggScope = "all"
		}
		tRows, aerr := s.teamRepo.TeamAggRows(aggScope, metric, start, end, 1000)
		if aerr != nil {
			return nil, aerr
		}
		// Filter to the organization's teams only.
		orgRows := make([]LeagueEntry, 0, len(tRows))
		for i, r := range tRows {
			if r.OrgID == nil || *r.OrgID != uint64(oid) {
				continue
			}
			orgRows = append(orgRows, LeagueEntry{
				Rank:        i + 1,
				OrgID:       int64(oid), // #nosec G115 -- orgID 为数据库组织 ID，取值远低于 int64 上界，DTO 口径即 int64，不发生实际回绕
				OrgName:     r.TeamName,
				Tier:        s.TierOf(i+1, len(tRows)),
				Score:       r.Score,
				MemberCount: r.MemberCount,
			})
		}
		return orgRows, nil
	})
	if err != nil {
		return nil, err
	}
	if limit > len(rows) {
		limit = len(rows)
	}
	orgIDInt64 := int64(oid) // #nosec G115 -- orgID 为数据库组织 ID，取值远低于 int64 上界，不发生实际回绕
	return &LeagueResult{Scope: scope, Metric: metric, OrgID: &orgIDInt64, Entries: rows[:limit]}, nil
}

// GetMyTeam returns the caller's team plus its all-time carbon leaderboard entry.
func (s *teamService) GetMyTeam(userID uint64) (*MyTeamResponse, error) {
	member, err := s.teamRepo.FindMember(userID)
	if err != nil {
		if errors.Is(err, errcode.ErrNotFound) {
			return nil, errcode.ErrNotInTeam
		}
		return nil, err
	}
	team, err := s.teamRepo.FindByID(member.TeamID)
	if err != nil {
		return nil, err
	}
	resp := &MyTeamResponse{
		TeamID:        team.ID,
		CaptainUserID: team.CaptainUserID,
		Role:          member.Role,
	}
	if entry, eerr := s.findTeamEntry(team.ID, "all", "carbon"); eerr == nil {
		resp.Entry = entry
	}
	return resp, nil
}

// findTeamEntry locates a team's leaderboard entry in the cached full ranking.
func (s *teamService) findTeamEntry(teamID uint64, scope, metric string) (*TeamLeaderboardEntry, error) {
	all, err := s.GetTeamLeaderboard(scope, metric, 1000, false)
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].TeamID == teamID {
			e := all[i]
			return &e, nil
		}
	}
	return nil, errcode.ErrNotFound
}

// GetTeamMembers returns the team's members ranked by individual carbon reduction.
func (s *teamService) GetTeamMembers(teamID, currentUserID uint64) (*TeamMemberList, error) {
	if _, err := s.teamRepo.FindByID(teamID); err != nil {
		return nil, err
	}
	members, err := s.teamRepo.ListMembers(teamID)
	if err != nil {
		return nil, err
	}

	type scoredMember struct {
		m      model.TeamMember
		carbon float64
		nick   string
		avatar string
	}
	scored := make([]scoredMember, 0, len(members))
	for _, m := range members {
		sm := scoredMember{m: m}
		if u, uerr := s.userRepo.FindByID(m.UserID); uerr == nil {
			sm.nick = u.Nickname
			sm.avatar = u.AvatarURL
		} else {
			sm.nick = "用户#" + strconv.FormatUint(m.UserID, 10)
		}
		if c, cerr := s.carbonRepo.CarbonForUser(m.UserID); cerr == nil {
			sm.carbon = c
		}
		scored = append(scored, sm)
	}
	sort.SliceStable(scored, func(i, j int) bool {
		return scored[i].carbon > scored[j].carbon
	})

	list := &TeamMemberList{TeamID: teamID}
	for i, sm := range scored {
		joined := sm.m.JoinedAt
		list.Members = append(list.Members, TeamMemberEntry{
			Rank:              i + 1,
			UserID:            sm.m.UserID,
			Nickname:          sm.nick,
			AvatarURL:         sm.avatar,
			CarbonReductionKg: sm.carbon,
			IsCaptain:         sm.m.Role == "captain",
			IsCurrentUser:     sm.m.UserID == currentUserID,
			Improved:          false,
			JoinedAt:          &joined,
		})
	}
	return list, nil
}

// JoinByInviteCode adds the user to the team identified by code (one-team-per-user).
func (s *teamService) JoinByInviteCode(userID uint64, code string) (*model.Team, error) {
	team, err := s.teamRepo.FindByInviteCode(code)
	if err != nil {
		if errors.Is(err, errcode.ErrNotFound) {
			return nil, errcode.ErrInviteCodeInvalid
		}
		return nil, err
	}
	// One-team-per-user guard (DB unique index is the ultimate safety net).
	if _, merr := s.teamRepo.FindMember(userID); merr == nil {
		return nil, errcode.ErrAlreadyInTeam
	} else if !errors.Is(merr, errcode.ErrNotFound) {
		return nil, merr
	}
	if err := s.teamRepo.AddMember(team.ID, userID, "member"); err != nil {
		return nil, errcode.ErrAlreadyInTeam
	}
	s.invalidateAll()
	return team, nil
}

// CreateTeam creates a team and (optionally) adds the designated captain as a member.
func (s *teamService) CreateTeam(name, typ string, captainUserID uint64, inviteCode string) (*model.Team, error) {
	if name == "" {
		return nil, errcode.ErrInvalidParam
	}
	if typ == "" {
		typ = "FREE"
	}
	switch typ {
	case "CLASS", "DORM", "FREE", "ORG":
	default:
		return nil, errcode.ErrInvalidParam
	}
	// Captain must not already belong to another team.
	if captainUserID != 0 {
		if _, merr := s.teamRepo.FindMember(captainUserID); merr == nil {
			return nil, errcode.ErrAlreadyInTeam
		} else if !errors.Is(merr, errcode.ErrNotFound) {
			return nil, merr
		}
	}
	// Invite code uniqueness (if supplied).
	if inviteCode != "" {
		if _, err := s.teamRepo.FindByInviteCode(inviteCode); err == nil {
			return nil, errcode.ErrTeamInviteCodeTaken
		} else if !errors.Is(err, errcode.ErrNotFound) {
			return nil, err
		}
	}

	team := &model.Team{
		Name:          name,
		Type:          typ,
		CaptainUserID: captainUserID,
		InviteCode:    inviteCode,
		Status:        "ACTIVE",
	}
	if err := s.teamRepo.Create(team); err != nil {
		return nil, err
	}
	if captainUserID != 0 {
		if err := s.teamRepo.AddMember(team.ID, captainUserID, "captain"); err != nil {
			return nil, err
		}
	}
	s.invalidateAll()
	return team, nil
}

// UpdateTeam applies a partial update; a captain_user_id change is double-written.
func (s *teamService) UpdateTeam(id uint64, changes map[string]interface{}) error {
	if _, err := s.teamRepo.FindByID(id); err != nil {
		return err
	}
	if raw, ok := changes["captain_user_id"]; ok {
		var capID uint64
		switch v := raw.(type) {
		case uint64:
			capID = v
		case float64:
			capID = uint64(v)
		}
		if capID != 0 {
			if err := s.teamRepo.SetCaptain(id, capID); err != nil {
				return err
			}
		}
		delete(changes, "captain_user_id")
	}
	if len(changes) == 0 {
		return nil
	}
	if err := s.teamRepo.Update(id, changes); err != nil {
		return err
	}
	s.invalidateAll()
	return nil
}

// DeactivateTeam soft-disables a team (status -> INACTIVE).
func (s *teamService) DeactivateTeam(id uint64) error {
	if _, err := s.teamRepo.FindByID(id); err != nil {
		return err
	}
	if err := s.teamRepo.Update(id, map[string]interface{}{"status": "INACTIVE"}); err != nil {
		return err
	}
	s.invalidateAll()
	return nil
}

// SetCaptain promotes a member to captain (double-write).
func (s *teamService) SetCaptain(teamID, userID uint64) error {
	if _, err := s.teamRepo.FindByID(teamID); err != nil {
		return err
	}
	if err := s.teamRepo.SetCaptain(teamID, userID); err != nil {
		return err
	}
	s.invalidateAll()
	return nil
}

// RemoveMember removes a user's membership (must belong to the given team).
func (s *teamService) RemoveMember(teamID, userID uint64) error {
	m, err := s.teamRepo.FindMember(userID)
	if err != nil {
		return err
	}
	if m.TeamID != teamID {
		return errcode.ErrNotInTeam
	}
	if err := s.teamRepo.RemoveMember(userID); err != nil {
		return err
	}
	s.invalidateAll()
	return nil
}

// ListAdminTeams returns the (paginated) admin team list, decorated with member
// count, total carbon, tier (from the all-time carbon ranking) and season score.
func (s *teamService) ListAdminTeams(q dto.ListQuery) ([]TeamAdminRow, int64, error) {
	teams, total, err := s.teamRepo.ListAdminFilter(q)
	if err != nil {
		return nil, 0, err
	}
	ids := make([]uint64, 0, len(teams))
	for _, t := range teams {
		ids = append(ids, t.ID)
	}

	// Tier from the full all-time carbon leaderboard (consistent ranking).
	leaderboard, lerr := s.GetTeamLeaderboard("all", "carbon", 1000, false)
	if lerr != nil {
		return nil, 0, lerr
	}
	tierByTeam := make(map[uint64]string, len(leaderboard))
	for _, e := range leaderboard {
		tierByTeam[e.TeamID] = e.Tier
	}

	// Member count + total carbon from the all-time carbon aggregation.
	carbonAgg, aerr := s.teamRepo.AggregateForTeams(ids, "all", "carbon", time.Time{}, time.Time{})
	if aerr != nil {
		return nil, 0, aerr
	}

	// Season score (zero when no season configured).
	seasonAgg := map[uint64]repository.TeamAggRow{}
	if season, serr := s.teamRepo.GetSeason(); serr == nil && season != nil {
		seasonAgg, aerr = s.teamRepo.AggregateForTeams(ids, "season", "carbon", season.StartAt, season.EndAt)
		if aerr != nil {
			return nil, 0, aerr
		}
	}

	rows := make([]TeamAdminRow, 0, len(teams))
	for _, t := range teams {
		row := TeamAdminRow{
			ID:            t.ID,
			Name:          t.Name,
			Type:          t.Type,
			CaptainUserID: t.CaptainUserID,
			Status:        t.Status,
			Tier:          tierByTeam[t.ID],
		}
		if c, ok := carbonAgg[t.ID]; ok {
			row.MemberCount = c.MemberCount
			row.TotalCarbonReductionKg = c.Score
		}
		if sg, ok := seasonAgg[t.ID]; ok {
			row.SeasonScore = sg.Score
		}
		if t.CaptainUserID != 0 {
			if u, uerr := s.userRepo.FindByID(t.CaptainUserID); uerr == nil {
				row.CaptainName = u.Nickname
			}
		}
		rows = append(rows, row)
	}
	return rows, total, nil
}

// invalidateAll drops every cached ranking (all scopes/metrics).
func (s *teamService) invalidateAll() {
	s.cache.InvalidatePrefix("all:")
	s.cache.InvalidatePrefix("week:")
	s.cache.InvalidatePrefix("month:")
	s.cache.InvalidatePrefix("season:")
}

// InvalidateLeaderboards is the exported wrapper used by recycling verification
// (FE-1): after a successful verify the public ranking must recompute. The big
// screen's freeze logic inspects the freeze config on each tick, so simply
// dropping the cache here is sufficient — when frozen the next BuildSnapshot
// re-serves the memoized frame and the public ranking stays put.
func (s *teamService) InvalidateLeaderboards() {
	s.invalidateAll()
}

// GetTeamGoalView returns the team's operator-set collective goal (F4) plus the
// pure progress decision. The single source of truth for each member's
// contribution is the team repo's verified-recycling aggregation (same 口径 as
// the leaderboard); the DECISION (tier / pct / milestone) is the pure
// engagement.EvaluateTeamGoal. No goal configured -> Configured=false, nil
// progress (nil-safe: the team page must never hard-fail).
func (s *teamService) GetTeamGoalView(teamID uint64) (*TeamGoalView, error) {
	if _, err := s.teamRepo.FindByID(teamID); err != nil {
		return nil, err
	}
	spec, err := s.teamRepo.GetTeamGoalSpec()
	if err != nil {
		return nil, err
	}
	if spec == nil {
		return &TeamGoalView{TeamID: teamID, Configured: false}, nil
	}

	// Resolve the window from the goal spec (a team goal always has a window).
	contribs, err := s.teamRepo.TeamMemberContributions(teamID, spec.StartAt, spec.EndAt)
	if err != nil {
		return nil, err
	}
	members := make([]engagement.MemberContribution, 0, len(contribs))
	for _, c := range contribs {
		switch spec.Metric {
		case engagement.MetricRecycledKg:
			members = append(members, engagement.MemberContribution{MemberUserID: c.UserID, Value: c.RecycledKg})
		case engagement.MetricVerifiedRecycles:
			members = append(members, engagement.MemberContribution{MemberUserID: c.UserID, Value: float64(c.VerifiedCount)})
		case engagement.MetricParticipationPct:
			var v float64
			if c.Active {
				v = 1
			}
			members = append(members, engagement.MemberContribution{MemberUserID: c.UserID, Value: v})
		}
	}
	// Resolve the durable ledger of tiers already cleared, so a milestone is
	// reported ONLY on the first crossing (the pure layer's "first crossing"
	// rule — passing nil here would re-fire the same milestone on every read,
	// a contribution-safety hole that lets a team re-claim an already-won
	// reward). A ledger read failure degrades to "nothing unlocked" (the
	// page stays up; the next read retries).
	unlocked, rerr := s.teamRepo.ReadUnlockedTiers(spec.ID)
	if rerr != nil {
		unlocked = map[string]bool{}
	}
	progress := engagement.EvaluateTeamGoal(*spec, members, unlocked)

	// Persist the newly-unlocked tier so subsequent reads do not re-fire it.
	// Only write when a milestone actually fired (a no-op read costs no
	// ledger mutation, avoiding gratuitous DB churn on every team-page load).
	if progress.MilestoneUnlocked != "" {
		newSet := make([]string, 0, len(unlocked)+1)
		for k := range unlocked {
			newSet = append(newSet, k)
		}
		newSet = append(newSet, progress.MilestoneUnlocked)
		if perr := s.teamRepo.RecordUnlockedTiers(spec.ID, newSet); perr != nil {
			// The decision is already correct for THIS read (the caller sees
			// the milestone); the next read re-fires it. Surface the write
			// failure rather than silently dropping it.
			return nil, perr
		}
	}
	return &TeamGoalView{TeamID: teamID, Configured: true, Goal: spec, Progress: &progress}, nil
}
