package service

import (
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func newCarbonService(t *testing.T, db *gorm.DB) CarbonService {
	t.Helper()
	return NewCarbonService(repository.NewCarbonRepository(db))
}

func TestCarbonService_Export(t *testing.T) {
	db := setupTestDB(t)
	svc := newCarbonService(t, db)
	coeffs := []model.CarbonCoefficient{
		{MaterialType: "PET", RecycleReductionFactor: 3.06, Source: "TIANGONG", FactorUnit: "kgCO2e/kg", StandardVersion: "v1.0"},
		{MaterialType: "HDPE", RecycleReductionFactor: 2.67, Source: "BUILTIN", FactorUnit: "kgCO2e/kg", StandardVersion: "v1.0"},
	}
	for _, c := range coeffs {
		require.NoError(t, svc.Upsert(&c))
	}
	exported, err := svc.Export()
	require.NoError(t, err)
	require.Len(t, exported, 2, "fresh DB: Export returns exactly the 2 upserted coefficients")
}

func TestCarbonService_ListMethodology(t *testing.T) {
	db := setupTestDB(t)
	svc := newCarbonService(t, db)
	coeffs := []model.CarbonCoefficient{
		{MaterialType: "PET", RecycleReductionFactor: 3.06, Source: "TIANGONG", FactorUnit: "kgCO2e/kg", StandardVersion: "v2.0", IsActive: true},
		{MaterialType: "HDPE", RecycleReductionFactor: 2.67, Source: "BUILTIN", FactorUnit: "kgCO2e/kg", StandardVersion: "v1.0", IsActive: true},
		{MaterialType: "PVC", RecycleReductionFactor: 2.71, Source: "CUSTOM", FactorUnit: "kgCO2e/kg", StandardVersion: "v1.0", IsActive: false},
	}
	for _, c := range coeffs {
		require.NoError(t, svc.Upsert(&c))
	}
	methods, err := svc.ListMethodology()
	require.NoError(t, err)
	// CO-5 起：DB 只配置了 PET/HDPE，其余材质按 BUILTIN 补全，否则披露与实际
	// 计算脱节（getCarbonFactor 回退到 BUILTIN）。总条数 = 7 种材质。
	require.Len(t, methods, 7)
	got := make(map[string]*model.CarbonCoefficient, len(methods))
	for i := range methods {
		require.True(t, methods[i].IsActive, "ListMethodology must return only active coefficients")
		got[methods[i].MaterialType] = &methods[i]
	}
	require.Equal(t, float64(3.06), got["PET"].RecycleReductionFactor, "operator-configured PET must win")
	require.Equal(t, "TIANGONG", got["PET"].Source)
	require.Equal(t, "v2.0", got["PET"].StandardVersion)
	require.Equal(t, float64(2.67), got["HDPE"].RecycleReductionFactor)
	// inactive PVC 行不参与披露，PVC 位置改由 BUILTIN 补齐（不是 CUSTOM）。
	require.Equal(t, "BUILTIN", got["PVC"].Source, "inactive operator row must not leak into disclosure")
	require.Equal(t, "BUILTIN", got["PP"].Source)
	require.NotEmpty(t, got["PP"].Boundary)
}

func TestCarbonService_Export_Empty(t *testing.T) {
	db := setupTestDB(t)
	svc := newCarbonService(t, db)
	exported, err := svc.Export()
	require.NoError(t, err)
	require.Len(t, exported, 0)
}

func TestCarbonService_ListMethodology_Empty(t *testing.T) {
	db := setupTestDB(t)
	svc := newCarbonService(t, db)
	methods, err := svc.ListMethodology()
	require.NoError(t, err)
	// 空库不等于「无可披露」：此刻计算走的就是 BUILTIN 表，披露必须跟上，
	// 否则对外 0 条、对内按 3.06 kgCO₂e/kg 记账。
	require.Len(t, methods, 7, "empty DB must still disclose the 7 BUILTIN factors actually in use")
	for _, m := range methods {
		require.Equal(t, "BUILTIN", m.Source)
		require.Greater(t, m.RecycleReductionFactor, float64(0))
		require.NotEmpty(t, m.Boundary, "披露必须带边界说明，否则等于免责声明没有对象")
		require.Equal(t, 2025, m.EffectiveFrom.Year(), "不能返回零值时间，前端会显示 0001-01-01")
	}
}

// TestNormalizeSource proves an unknown/blank provenance is coerced to BUILTIN
// so an external import can never silently bypass the audit trail, and that
// case-insensitive / padded known values are normalized to the enum member.
func TestNormalizeSource(t *testing.T) {
	require.Equal(t, "TIANGONG", normalizeSource("TIANGONG"))
	require.Equal(t, "IPCC", normalizeSource("  ipcc "))
	require.Equal(t, "CUSTOM", normalizeSource("custom"))
	require.Equal(t, "BUILTIN", normalizeSource("WEIRD-SOURCE"))
	require.Equal(t, "BUILTIN", normalizeSource(""))
	require.Equal(t, "BUILTIN", normalizeSource("   "))
}
