package service

import (
	"strings"

	"github.com/plastic-chain/backend/internal/domain/carbon"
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
	// List returns every configured coefficient (active or not) with provenance.
	List() ([]model.CarbonCoefficient, error)
	// EffectiveList returns the coefficients that are actually in force right now:
	// configured rows plus BUILTIN fallbacks for every material the operator has
	// not configured yet. This is what the admin page must show, because an empty
	// table there does NOT mean "no factor is being applied" — the recycling
	// service still charges PET at the BUILTIN 3.06 kgCO₂e/kg.
	EffectiveList() ([]model.CarbonCoefficient, error)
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

// EffectiveList 返回「此刻真正在生效」的因子集合：配置行 + 未配置材质的内置回退行。
//
// 为什么后台必须看这个而不是 List：库里一行都没配置时 List 返回空数组，后台页面写
// 「暂无碳因子」，可回收单此刻正按 domain/carbon 的内置表在算（PET 3.06 kgCO₂e/kg）。
// 运营看到的「没有因子」和系统实际在用的因子是两回事——他以为没在管碳账，
// 实际动手的那张表根本没上屏。Export 仍走 List（导出要能回灌配置，不能混入幻影行）。
//
// 内置回退行没有主键（id=0），前端据此标注「未落库」；运营保存一次才真正写进配置表。
func (s *carbonService) EffectiveList() ([]model.CarbonCoefficient, error) {
	rows, err := s.repo.ListWithSource()
	if err != nil {
		return nil, err
	}
	return mergeBuiltinDisclosures(rows), nil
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
//
// CO-5 补全：数据库里没配置的材质，用 BUILTIN 表补一条 —— 因为那些材质此刻
// 就是按 BUILTIN 因子在算（recyclingService.getCarbonFactor 的回退路径）。
// 只回 DB 会让披露与计算脱节：对外「0 条口径」，对内按 3.06 kgCO₂e/kg 记账。
// 已配置的材质以运营为准（可能来自天工/IPCC 导入），不覆盖。
func (s *carbonService) ListMethodology() ([]model.CarbonCoefficient, error) {
	rows, err := s.repo.ListMethodology()
	if err != nil {
		return nil, err
	}
	return mergeBuiltinDisclosures(rows), nil
}

// mergeBuiltinDisclosures 补齐未配置材质，并保持「运营行在前、内置行在后」的稳定顺序。
func mergeBuiltinDisclosures(configured []model.CarbonCoefficient) []model.CarbonCoefficient {
	seen := make(map[string]bool, len(configured))
	out := make([]model.CarbonCoefficient, 0, len(configured)+7)
	for _, c := range configured {
		out = append(out, c)
		seen[strings.ToUpper(strings.TrimSpace(c.MaterialType))] = true
	}
	// BUILTIN 行的生效起点与 builtin 表上线一致；零值 time 会让前端显示 0001-01-01。
	effectiveFrom := carbon.BuiltinEffectiveFrom
	for _, d := range carbon.BuiltinDisclosures() {
		if seen[d.Material] {
			continue
		}
		out = append(out, model.CarbonCoefficient{
			MaterialType:            d.Material,
			RecycleReductionFactor:  d.Factor,
			TransportEmissionFactor: 0.1,
			ProcessingEnergyFactor:  0.05,
			GridElectricityEmission: 0.5835,
			FactorUnit:              "kgCO₂e/kg",
			IsActive:                true,
			EffectiveFrom:           effectiveFrom,
			Source:                  "BUILTIN",
			SourceName:              carbon.BuiltinSourceName,
			StandardVersion:         carbon.BuiltinStandardVersion,
			SourceURL:               carbon.BuiltinSourceURL,
			Boundary:                carbon.BuiltinBoundaryNote,
			UncertaintyNote:         carbon.BuiltinUncertaintyNote,
		})
	}
	return out
}
