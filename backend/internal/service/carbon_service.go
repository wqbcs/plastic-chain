package service

import (
	"strings"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/errcode"
)

// CarbonService manages per-material LCA emission/reduction coefficients (CO-4).
// Factors are operator-entered or imported from an external LCA source
// (e.g. 天工 / IPCC) as a quarterly sync; the `source` field records provenance
// so every factor is auditable. This service NEVER alters the
// `carbon_score = weightKg × factor` computation chain — it only supplies the
// factor values read by recycling_service.getCarbonFactor.
type CarbonService interface {
	// List returns every coefficient (active or not) with provenance, for admin.
	List() ([]model.CarbonCoefficient, error)
	// Upsert inserts or updates the coefficient for a material_type.
	Upsert(coeff *model.CarbonCoefficient) error
	// Import validates and upserts every row, returning the count applied.
	Import(rows []model.CarbonCoefficient) (int, error)
	// Export returns the current coefficient set (admin download).
	Export() ([]model.CarbonCoefficient, error)
	// ListMethodology returns active coefficients with full CO-5 disclosure
	// fields for the public methodology endpoint.
	ListMethodology() ([]model.CarbonCoefficient, error)
}

type carbonService struct {
	repo *repository.CarbonRepository
}

// validSources is the allow-list for the coefficient `source` provenance enum.
// Anything else is coerced to BUILTIN so an unknown import never silently
// bypasses the audit trail.
var validSources = map[string]bool{
	"BUILTIN":  true,
	"TIANGONG": true,
	"IPCC":     true,
	"CUSTOM":   true,
}

// NewCarbonService builds a CarbonService from the repository.
func NewCarbonService(repo *repository.CarbonRepository) CarbonService {
	return &carbonService{repo: repo}
}

// normalizeSource coerces an arbitrary source string to a known enum member.
func normalizeSource(src string) string {
	up := strings.ToUpper(strings.TrimSpace(src))
	if !validSources[up] {
		return "BUILTIN"
	}
	return up
}

// List returns every coefficient with provenance.
func (s *carbonService) List() ([]model.CarbonCoefficient, error) {
	return s.repo.ListWithSource()
}

// Upsert inserts or updates a single coefficient, normalizing its source.
func (s *carbonService) Upsert(coeff *model.CarbonCoefficient) error {
	if coeff == nil {
		return errcode.ErrInvalidParam
	}
	if coeff.MaterialType == "" {
		return errcode.ErrInvalidParam
	}
	coeff.Source = normalizeSource(coeff.Source)
	return s.repo.UpsertCoefficient(coeff)
}

// Import validates and upserts every row, returning the count applied.
func (s *carbonService) Import(rows []model.CarbonCoefficient) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	for i := range rows {
		if rows[i].MaterialType == "" {
			return 0, errcode.ErrInvalidParam
		}
		rows[i].Source = normalizeSource(rows[i].Source)
	}
	return s.repo.ImportCoefficients(rows)
}

// Export returns the current coefficient set for admin download.
func (s *carbonService) Export() ([]model.CarbonCoefficient, error) {
	return s.repo.ListWithSource()
}

// ListMethodology returns active coefficients with full disclosure fields.
func (s *carbonService) ListMethodology() ([]model.CarbonCoefficient, error) {
	return s.repo.ListMethodology()
}
