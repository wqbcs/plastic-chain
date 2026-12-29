package service

import (
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/repository"
	"github.com/plastic-chain/backend/pkg/errcode"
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

// Import 空批次是幂等无操作，不算错误。
func TestCarbonService_Import_Empty(t *testing.T) {
	db := setupTestDB(t)
	svc := newCarbonService(t, db)

	count, err := svc.Import(nil)
	require.NoError(t, err)
	require.Equal(t, 0, count)
}

// 缺材质类型的导入行必须在落库前被拒，不能写一条无归属因子进表。
func TestCarbonService_Import_MissingMaterialType(t *testing.T) {
	db := setupTestDB(t)
	svc := newCarbonService(t, db)

	rows := []model.CarbonCoefficient{
		{MaterialType: "PET", RecycleReductionFactor: 3.06, Source: "TIANGONG"},
		{MaterialType: "", RecycleReductionFactor: 2.67, Source: "BUILTIN"},
	}
	count, err := svc.Import(rows)
	require.ErrorIs(t, err, errcode.ErrInvalidParam)
	require.Equal(t, 0, count)
}

// 合法批次按行落库，来源经 normalizeSource 归一（含大小写/空格清洗）。
func TestCarbonService_Import_PersistsAndNormalizes(t *testing.T) {
	db := setupTestDB(t)
	svc := newCarbonService(t, db)

	rows := []model.CarbonCoefficient{
		{MaterialType: "PET", RecycleReductionFactor: 3.06, Source: "  ipcc ", FactorUnit: "kgCO2e/kg", StandardVersion: "v1.0"},
		{MaterialType: "HDPE", RecycleReductionFactor: 2.67, Source: "custom", FactorUnit: "kgCO2e/kg", StandardVersion: "v1.0"},
	}
	count, err := svc.Import(rows)
	require.NoError(t, err)
	require.Equal(t, 2, count)

	exported, err := svc.Export()
	require.NoError(t, err)
	require.Len(t, exported, 2)
	got := make(map[string]string, len(exported))
	for _, c := range exported {
		got[c.MaterialType] = c.Source
	}
	require.Equal(t, "IPCC", got["PET"], "导入来源必须按枚举归一")
	require.Equal(t, "CUSTOM", got["HDPE"])
}
