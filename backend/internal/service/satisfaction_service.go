package service

import (
	"errors"
	"math"
	"time"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
)

// SatisfactionService collects NPS / CSAT feedback and computes standard
// experience-management metrics. Scoring follows the open-source survey
// convention (SurveyJS / Formbricks):
//   - NPS  = (% promoters[9-10] − % detractors[0-6]) × 100, rounded to int.
//   - CSAT = average of 1-5 satisfaction scores.
//   - CSI  = CSAT / 5 × 100 (0-100 index).
//
// A 30-day per-user throttle (regardless of scope) mirrors 小桔 NPS's
// "30天内不再显示" behavior, avoiding survey fatigue (Formbricks pitfall).
type SatisfactionService interface {
	// Submit records a single NPS/CSAT response for userID. Returns
	// ErrSatisfactionThrottled if the user already responded within the window,
	// or ErrSatisfactionInvalid if a score is out of range.
	Submit(userID uint64, req SatisfactionSubmitRequest) (*model.SatisfactionSurvey, error)
	// Aggregate computes NPS / CSAT / CSI metrics for a scope.
	Aggregate(scope string) (SatisfactionAggregate, error)
	// CanSubmit reports whether userID may submit now (throttle check).
	CanSubmit(userID uint64) (bool, error)
}

// SatisfactionSubmitRequest is the wire payload for a single survey response.
// Either NpsScore or CsatScore (or both) may be provided.
type SatisfactionSubmitRequest struct {
	Scope     string `json:"scope"`
	NpsScore  *int   `json:"nps_score"`
	CsatScore *int   `json:"csat_score"`
	Comment   string `json:"comment"`
}

// SatisfactionAggregate is the computed metric set for a scope.
type SatisfactionAggregate struct {
	Scope      string  `json:"scope"`
	Count      int     `json:"count"`
	NPS        int     `json:"nps"`
	CSAT       float64 `json:"csat"`
	CSI        float64 `json:"csi"`
	Promoters  int     `json:"promoters"`
	Passives   int     `json:"passives"`
	Detractors int     `json:"detractors"`
}

// ErrSatisfactionThrottled indicates the user already responded within the
// 30-day window.
var ErrSatisfactionThrottled = errors.New("satisfaction: submit throttled (already responded within 30 days)")

// ErrSatisfactionInvalid indicates a score was outside its valid range.
var ErrSatisfactionInvalid = errors.New("satisfaction: invalid score range")

const satisfactionThrottleWindow = 30 * 24 * time.Hour

type satisfactionService struct {
	repo *repository.SatisfactionRepository
}

// NewSatisfactionService builds a SatisfactionService backed by the repo.
func NewSatisfactionService(repo *repository.SatisfactionRepository) SatisfactionService {
	return &satisfactionService{repo: repo}
}

// CanSubmit reports whether userID may submit now (throttle check).
func (s *satisfactionService) CanSubmit(userID uint64) (bool, error) {
	since := time.Now().Add(-satisfactionThrottleWindow)
	n, err := s.repo.CountByUserSince(userID, since)
	if err != nil {
		return false, err
	}
	return n == 0, nil
}

// Submit records a single response, enforcing range validation + throttle.
func (s *satisfactionService) Submit(userID uint64, req SatisfactionSubmitRequest) (*model.SatisfactionSurvey, error) {
	scope := req.Scope
	if scope == "" {
		scope = "global"
	}
	if err := validateScores(req.NpsScore, req.CsatScore); err != nil {
		return nil, err
	}
	can, err := s.CanSubmit(userID)
	if err != nil {
		return nil, err
	}
	if !can {
		return nil, ErrSatisfactionThrottled
	}
	row := &model.SatisfactionSurvey{
		UserID:    userID,
		Scope:     scope,
		NpsScore:  req.NpsScore,
		CsatScore: req.CsatScore,
		Comment:   req.Comment,
	}
	if err := s.repo.Create(row); err != nil {
		return nil, err
	}
	return row, nil
}

// Aggregate computes NPS / CSAT / CSI metrics for a scope in pure Go.
func (s *satisfactionService) Aggregate(scope string) (SatisfactionAggregate, error) {
	rows, err := s.repo.ListByScope(scope)
	if err != nil {
		return SatisfactionAggregate{}, err
	}
	var promoters, passives, detractors, npsCount int
	var csatSum float64
	var csatCount int
	for _, r := range rows {
		if r.NpsScore != nil {
			npsCount++
			switch {
			case *r.NpsScore >= 9:
				promoters++
			case *r.NpsScore <= 6:
				detractors++
			default:
				passives++
			}
		}
		if r.CsatScore != nil {
			csatSum += float64(*r.CsatScore)
			csatCount++
		}
	}
	agg := SatisfactionAggregate{
		Scope:      scope,
		Count:      len(rows),
		Promoters:  promoters,
		Passives:   passives,
		Detractors: detractors,
	}
	if npsCount > 0 {
		agg.NPS = int(math.Round(float64(promoters-detractors) / float64(npsCount) * 100))
	}
	if csatCount > 0 {
		agg.CSAT = math.Round(csatSum/float64(csatCount)*10) / 10
		agg.CSI = math.Round(agg.CSAT/5*100*10) / 10
	}
	return agg, nil
}

// validateScores enforces NPS ∈ [0,10] and CSAT ∈ [1,5]; at least one must be set.
func validateScores(nps, csat *int) error {
	if nps == nil && csat == nil {
		return ErrSatisfactionInvalid
	}
	if nps != nil && (*nps < 0 || *nps > 10) {
		return ErrSatisfactionInvalid
	}
	if csat != nil && (*csat < 1 || *csat > 5) {
		return ErrSatisfactionInvalid
	}
	return nil
}
