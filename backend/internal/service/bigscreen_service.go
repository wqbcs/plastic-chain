package service

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/plastic-chain/backend/internal/repository"
)

// Freeze configuration keys (stored in SysConfig, written by the admin
// BigScreenConfig view, read by the big screen). When enabled, the public
// leaderboard is "frozen" — the big screen keeps serving the memoized snapshot
// taken at freeze time, and verifications no longer move the public ranking.
const (
	freezeEnabledKey = "leaderboard.freeze.enabled"
	freezeAtKey      = "leaderboard.freeze.at"
	freezeLabelKey   = "leaderboard.freeze.label"
)

// LeaderboardSnapshot is the realtime payload pushed to the "board:live" room
// (§3.3 ①). It carries a fixed `type` discriminator and `ts` so the frontend
// can append it to a ring buffer without re-parsing the schema.
type LeaderboardSnapshot struct {
	Type string `json:"type"` // "leaderboard_snapshot"
	Ts   int64  `json:"ts"`   // epoch millis
	// Scope / Metric echo the request so a multi-board deployment can tell frames apart.
	Scope  string `json:"scope"`
	Metric string `json:"metric"`
	// Frozen is true when the public ranking is locked (封榜).
	Frozen bool `json:"frozen"`
	// FreezeLabel is the human-readable contest name shown on the frozen board.
	FreezeLabel string `json:"freeze_label"`
	// FreezeCountdownSec is seconds until the freeze takes effect (0 once active).
	FreezeCountdownSec int64 `json:"freeze_countdown_sec"`
	// TotalCarbonKg is the headline aggregate (carbon-reduction kg for the carbon
	// metric, points for the points metric).
	TotalCarbonKg float64 `json:"total_carbon_kg"`
	// Participants is the total number of registered users.
	Participants int64 `json:"participants"`
	// Teams is the top-N team ranking (default 10).
	Teams []TeamLeaderboardEntry `json:"teams"`
	// Personal is the top-N personal ranking (default 20).
	Personal []LeaderboardEntry `json:"personal"`
}

// BigScreenService builds the realtime leaderboard snapshot for the SP-1 big
// screen. It reads the team + personal leaderboards plus the freeze config and
// memoizes the snapshot while frozen so the public ranking is stable.
type BigScreenService struct {
	teamSvc        TeamService
	leaderboardSvc LeaderboardService
	userRepo       *repository.UserRepository
	sysConfigRepo  *repository.SysConfigRepository

	mu             sync.Mutex
	frozenSnapshot *LeaderboardSnapshot
}

// NewBigScreenService wires the dependencies needed to build snapshots.
func NewBigScreenService(
	teamSvc TeamService,
	leaderboardSvc LeaderboardService,
	userRepo *repository.UserRepository,
	sysConfigRepo *repository.SysConfigRepository,
) *BigScreenService {
	return &BigScreenService{
		teamSvc:        teamSvc,
		leaderboardSvc: leaderboardSvc,
		userRepo:       userRepo,
		sysConfigRepo:  sysConfigRepo,
	}
}

// BuildSnapshot assembles the current leaderboard snapshot for scope/metric.
// When frozen, it returns the memoized snapshot (re-taken whenever freeze turns
// OFF then ON again) so the public ranking does not move.
func (s *BigScreenService) BuildSnapshot(scope, metric string, limit int) (*LeaderboardSnapshot, error) {
	if scope == "" {
		scope = "all"
	}
	if metric == "" {
		metric = "carbon"
	}
	if limit <= 0 {
		limit = 10
	}

	frozen, label, countdown := s.readFreeze()

	if frozen {
		s.mu.Lock()
		if s.frozenSnapshot == nil {
			s.frozenSnapshot = s.build(scope, metric, limit, true, label, countdown)
		} else {
			// Keep the frozen data identical; only advance the monotonic ts so
			// the client can detect a live (but frozen) frame.
			s.frozenSnapshot.Ts = time.Now().UnixMilli()
			s.frozenSnapshot.FreezeLabel = label
			s.frozenSnapshot.FreezeCountdownSec = countdown
		}
		snap := s.frozenSnapshot
		s.mu.Unlock()
		return snap, nil
	}

	// Not frozen: rebuild and refresh the memoized base (used the moment a
	// freeze is enabled).
	snap := s.build(scope, metric, limit, false, label, countdown)
	s.mu.Lock()
	s.frozenSnapshot = snap
	s.mu.Unlock()
	return snap, nil
}

// build assembles a fresh snapshot. Errors from sub-queries are swallowed so a
// single transient failure never blocks the whole board (the hub skips a failed
// tick anyway).
func (s *BigScreenService) build(scope, metric string, limit int, frozen bool, label string, countdown int64) *LeaderboardSnapshot {
	teams, _ := s.teamSvc.GetTeamLeaderboard(scope, metric, limit, false)
	personal, _ := s.leaderboardSvc.GetTop(metric, 20)

	var total float64
	for _, t := range teams {
		if metric == "carbon" {
			total += t.TotalCarbonReductionKg
		} else {
			total += t.TotalPoints
		}
	}

	participants, _ := s.userRepo.CountAll()

	return &LeaderboardSnapshot{
		Type:               "leaderboard_snapshot",
		Ts:                 time.Now().UnixMilli(),
		Scope:              scope,
		Metric:             metric,
		Frozen:             frozen,
		FreezeLabel:        label,
		FreezeCountdownSec: countdown,
		TotalCarbonKg:      total,
		Participants:       participants,
		Teams:              teams,
		Personal:           personal,
	}
}

// readFreeze reads the freeze configuration from SysConfig. Any read error is
// treated as "not frozen" with sensible defaults.
func (s *BigScreenService) readFreeze() (bool, string, int64) {
	enabled := false
	if cfg, err := s.sysConfigRepo.GetByKey(freezeEnabledKey); err == nil {
		enabled = strings.EqualFold(strings.TrimSpace(cfg.ConfigValue), "true")
	}

	label := ""
	if cfg, err := s.sysConfigRepo.GetByKey(freezeLabelKey); err == nil {
		label = cfg.ConfigValue
	}

	var countdown int64
	if cfg, err := s.sysConfigRepo.GetByKey(freezeAtKey); err == nil && cfg.ConfigValue != "" {
		if t, perr := time.Parse(time.RFC3339, strings.TrimSpace(cfg.ConfigValue)); perr == nil {
			if d := time.Until(t); d > 0 {
				countdown = int64(d.Seconds())
			}
		}
	}
	return enabled, label, countdown
}

// LeaderboardProvider adapts BigScreenService to the ws.SnapshotProvider
// interface so the realtime hub can tick it onto the "board:live" room. Scope
// and metric are mutable (set from the WS query on connect) so a single board
// deployment can target a different contest without restarting.
type LeaderboardProvider struct {
	svc    *BigScreenService
	mu     sync.RWMutex
	scope  string
	metric string
}

// NewLeaderboardProvider builds a provider with default scope/metric.
func NewLeaderboardProvider(svc *BigScreenService, scope, metric string) *LeaderboardProvider {
	if scope == "" {
		scope = "all"
	}
	if metric == "" {
		metric = "carbon"
	}
	return &LeaderboardProvider{svc: svc, scope: scope, metric: metric}
}

// SetScopeMetric updates the provider's target scope/metric (called on connect).
func (p *LeaderboardProvider) SetScopeMetric(scope, metric string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if scope != "" {
		p.scope = scope
	}
	if metric != "" {
		p.metric = metric
	}
}

// BuildPayload renders the current snapshot as JSON for the hub.
func (p *LeaderboardProvider) BuildPayload() ([]byte, error) {
	p.mu.RLock()
	scope, metric := p.scope, p.metric
	p.mu.RUnlock()
	snap, err := p.svc.BuildSnapshot(scope, metric, 0)
	if err != nil {
		return nil, err
	}
	return json.Marshal(snap)
}
