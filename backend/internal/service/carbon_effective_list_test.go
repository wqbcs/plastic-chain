package service

import (
	"testing"

	"github.com/plastic-chain/backend/internal/domain/carbon"
	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
)

// EffectiveList 是后台「碳因子管理」页真正的数据源，语义必须与 List / Export 分开锁住：
//  1. 空库时不能返回空数组 —— 那时系统正按内置表在算，空表会骗运营「没在管碳账」；
//  2. 内置回退行不能带主键 —— 前端靠 id==0 标注「未落库」，带主键会被误当成已配置；
//  3. Export 仍只导出配置行 —— 导出的文件是要被回灌的，混入幻影行会污染台账；
//  4. 配置了某材质后，该材质只剩运营那一行，不出现「内置 + 运营」两个不同数字。
func TestCarbonService_EffectiveList(t *testing.T) {
	db := setupTestDB(t)
	svc := newCarbonService(t, db)

	t.Run("空库：内置因子全部上屏且都未落库", func(t *testing.T) {
		rows, err := svc.EffectiveList()
		require.NoError(t, err)
		require.Len(t, rows, len(carbon.BuiltinDisclosures()),
			"空库时后台仍须看到此刻在生效的内置因子")

		for _, r := range rows {
			require.Zero(t, r.ID, "%s 是内置回退行，不能带主键", r.MaterialType)
			require.Equal(t, "BUILTIN", r.Source)
			require.Equal(t, carbon.BuiltinReductionFactor(r.MaterialType), r.RecycleReductionFactor,
				"%s 后台展示的因子必须就是计算用的那个数", r.MaterialType)
			require.Equal(t, carbon.BuiltinSourceName, r.SourceName, "%s 的来源可追溯", r.MaterialType)
		}

		// 同一时刻 List（配置行）应为空 —— 两者语义不同，谁都不能替谁。
		configured, err := svc.List()
		require.NoError(t, err)
		require.Empty(t, configured)
	})

	t.Run("配置后：该材质只留运营行，Export 不含内置幻影", func(t *testing.T) {
		pet := model.CarbonCoefficient{
			MaterialType: "PET", RecycleReductionFactor: 2.36,
			TransportEmissionFactor: 0.1, ProcessingEnergyFactor: 0.05,
			GridElectricityEmission: 0.5835, FactorUnit: "kgCO₂e/kg",
			IsActive: true, Source: "TIANGONG", StandardVersion: "v2.1",
		}
		require.NoError(t, svc.Upsert(&pet))

		rows, err := svc.EffectiveList()
		require.NoError(t, err)
		require.Len(t, rows, len(carbon.BuiltinDisclosures()))

		var petRows []model.CarbonCoefficient
		for _, r := range rows {
			if r.MaterialType == "PET" {
				petRows = append(petRows, r)
			}
		}
		require.Len(t, petRows, 1, "PET 不能同时出现运营行和内置行")
		require.NotZero(t, petRows[0].ID, "运营行必须带主键")
		require.Equal(t, 2.36, petRows[0].RecycleReductionFactor)
		require.Equal(t, "TIANGONG", petRows[0].Source)

		exported, err := svc.Export()
		require.NoError(t, err)
		require.Len(t, exported, 1, "导出只含真正落库的配置行")
		require.Equal(t, "PET", exported[0].MaterialType)
	})
}
