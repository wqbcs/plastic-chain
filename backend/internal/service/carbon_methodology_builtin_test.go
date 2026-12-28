package service

import (
	"testing"

	"github.com/plastic-chain/backend/internal/domain/carbon"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
)

// mergeBuiltinDisclosures 是本轮 CO-5 修复的核心逻辑，单独锁住它的语义：
//  1. 运营配置的材质优先，且不能被 BUILTIN 覆盖成两行；
//  2. 未配置的材质必须补齐，因为此刻计算用的就是 BUILTIN 因子；
//  3. 补齐行的披露字段完整（来源/版本/URL/边界/不确定度），否则前端只能显示一个光裸数字；
//  4. 顺序稳定：运营行在前，内置行按固定品类顺序排在后面。
func TestMergeBuiltinDisclosures(t *testing.T) {
	t.Run("空库补齐全部内置因子且字段完整", func(t *testing.T) {
		got := mergeBuiltinDisclosures(nil)
		require.Len(t, got, len(carbon.BuiltinDisclosures()))
		for i, d := range carbon.BuiltinDisclosures() {
			row := got[i]
			require.Equal(t, d.Material, row.MaterialType, "顺序必须与 BuiltinDisclosures 一致")
			require.Equal(t, d.Factor, row.RecycleReductionFactor, "披露的因子必须就是计算用的因子")
			require.Equal(t, "BUILTIN", row.Source)
			require.True(t, row.IsActive)
			require.Equal(t, carbon.BuiltinSourceName, row.SourceName)
			require.Equal(t, carbon.BuiltinStandardVersion, row.StandardVersion)
			require.Equal(t, carbon.BuiltinSourceURL, row.SourceURL)
			require.Equal(t, carbon.BuiltinBoundaryNote, row.Boundary)
			require.Equal(t, carbon.BuiltinUncertaintyNote, row.UncertaintyNote)
			require.Equal(t, 2025, row.EffectiveFrom.Year())
			require.Equal(t, "kgCO₂e/kg", row.FactorUnit)
		}
	})

	t.Run("运营行优先且不重复", func(t *testing.T) {
		configured := []model.CarbonCoefficient{
			{MaterialType: "PET", RecycleReductionFactor: 1.11, Source: "TIANGONG", SourceName: "天工", IsActive: true},
			{MaterialType: "HDPE", RecycleReductionFactor: 2.22, Source: "IPCC", IsActive: true},
		}
		got := mergeBuiltinDisclosures(configured)
		require.Len(t, got, len(carbon.BuiltinDisclosures()), "补全后仍是 7 种材质，不能出现重复行")

		seen := map[string]int{}
		for _, r := range got {
			seen[r.MaterialType]++
		}
		require.Equal(t, 1, seen["PET"])
		require.Equal(t, 1, seen["HDPE"])

		// 前两行就是运营行（顺序稳定），且值没有被内置表改写。
		require.Equal(t, "PET", got[0].MaterialType)
		require.Equal(t, float64(1.11), got[0].RecycleReductionFactor)
		require.Equal(t, "TIANGONG", got[0].Source)
		require.Equal(t, float64(2.22), got[1].RecycleReductionFactor)

		// 剩下的行全部来自 BUILTIN。
		for _, r := range got[2:] {
			require.Equal(t, "BUILTIN", r.Source, "%s 应来自内置表", r.MaterialType)
		}
	})

	t.Run("材质大小写与空格容错", func(t *testing.T) {
		configured := []model.CarbonCoefficient{
			{MaterialType: " pet ", RecycleReductionFactor: 9.99, Source: "CUSTOM", IsActive: true},
		}
		got := mergeBuiltinDisclosures(configured)
		// " pet " 已配置 → 不再补 PET 的内置行（否则同一材质出现两个不同的对外数字）。
		require.Len(t, got, len(carbon.BuiltinDisclosures()))
		count := 0
		for _, r := range got {
			if r.MaterialType == "PET" {
				count++
			}
		}
		require.Equal(t, 0, count, "已配置的材质不应再补内置行")
	})
}
