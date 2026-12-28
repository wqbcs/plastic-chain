// Package carbon centralizes the LCA reduction-factor math for the 塑链 circular
// system. Keeping these factors and their methodology in one framework-agnostic,
// unit-tested domain package is what lets the carbon_score computation chain stay
// free of hardcoded magic numbers scattered across services (avoid-hardcoding).
//
// Methodology (ref: ISO 14040/44; IPCC AR6 100-year GWP):
//   - Functional unit: 1 kg of post-consumer recycled polymer.
//   - System boundary: cradle-to-gate (post-consumer collection → recycled pellet/product).
//   - Factor semantics: kg CO2e AVOIDED per kg of plastic recycled, versus the
//     combined virgin-production + incineration/landfill baseline.
package carbon

import "time"

// Methodology documents the LCA basis for BuiltinReductionFactor.
const (
	// Boundary is the system boundary assumed by the reduction factors.
	Boundary = "cradle-to-gate"
	// GWPBasis is the global-warming-potential characterization used.
	GWPBasis = "IPCC AR6 100yr"
	// FunctionalUnit is the reference quantity for the factors.
	FunctionalUnit = "1 kg recycled polymer"
)

// builtinReductionFactors is the single source of truth for BUILTIN reduction
// factors, used as the fallback when no operator-managed CarbonCoefficient row
// is configured. Values mirror the historical BUILTIN defaults to preserve
// existing carbon_score behavior.
//
// NOTE: these differ from the DB seed defaults (sql/migrations/seed.go:
// LDPE 2.52, HDPE 2.18, PET 2.36). That discrepancy should be reconciled by
// operator configuration (CarbonService.Upsert) rather than by changing this
// builtin table, so the fallback stays stable and auditable.
var builtinReductionFactors = map[string]float64{
	"PET":   3.06,
	"HDPE":  2.67,
	"PVC":   2.71,
	"LDPE":  2.43,
	"PP":    2.29,
	"PS":    2.80,
	"OTHER": 2.50,
}

// BuiltinReductionFactor returns the BUILTIN reduction factor (kg CO2e/kg) for a
// material, defaulting to the OTHER factor (2.50) for unknown materials.
func BuiltinReductionFactor(material string) float64 {
	if v, ok := builtinReductionFactors[material]; ok {
		return v
	}
	return builtinReductionFactors["OTHER"]
}

// AvoidedEmissions returns the estimated avoided CO2e (kg) for recycling
// weightKg kg of the given material using the BUILTIN reduction factor.
func AvoidedEmissions(material string, weightKg float64) float64 {
	return weightKg * BuiltinReductionFactor(material)
}

// ---------------------------------------------------------------------------
// CO-5 公开披露元数据
//
// 为什么这些常量必须跟 builtinReductionFactors 放在同一个包里：
// 运营没在 carbon_coefficients 表里配置任何行时，`carbon_score` 用的是下面这张
// BUILTIN 表的因子（recyclingService.getCarbonFactor 的回退路径）。此时如果
// /carbon/methodology 只读数据库，披露结果就是「0 条因子」——对外说「无可披露
// 口径」，对内却按 3.06 kgCO₂e/kg 在算。数字与披露必须同源，否则「可核对」
// 就是一句空话。披露用的来源/边界/不确定度因此也放在这里，改表必改披露。
// ---------------------------------------------------------------------------

const (
	// BuiltinSourceName 是 BUILTIN 因子的人可读出处（CO-5 source_name）。
	BuiltinSourceName = "塑链内置减排因子表（ISO 14040/44；IPCC AR6 100 年 GWP）"
	// BuiltinStandardVersion 是该表的方法学版本；改因子必须同时升版本。
	BuiltinStandardVersion = "v1"
	// BuiltinSourceURL 指向 GWP 表征依据的公开原文（IPCC AR6 WG1）。
	BuiltinSourceURL = "https://www.ipcc.ch/report/ar6/wg1/"
	// BuiltinBoundaryNote 是本表核算边界的完整说明。
	BuiltinBoundaryNote = "cradle-to-gate：废塑料回收 → 再生粒子/制品；对比基准为原生树脂生产 + 焚烧/填埋"
	// BuiltinUncertaintyNote 如实说明本表没有做量化不确定度评估，
	// 不写「±20%」这类没有计算依据的数字。
	BuiltinUncertaintyNote = "未量化：本表为平台内置简化因子，未涵盖上游树脂工艺差异与下游再生工艺差异；仅供个人激励与趋势比较"
)

// builtinFactorOrder 固定披露顺序：先按常见回收品类，OTHER 永远排最后。
// 显式排序（而不是遍历 map）是为了让每次请求返回的顺序稳定，前端不做二次排序。
var builtinFactorOrder = []string{"PET", "HDPE", "PP", "LDPE", "PS", "PVC", "OTHER"}

// BuiltinDisclosure 是一条内置因子的公开披露记录。
type BuiltinDisclosure struct {
	Material string
	Factor   float64
}

// BuiltinEffectiveFrom 是内置因子表的生效起点。取固定日期而非 time.Now()：
// 披露页要把「这套数字从哪天开始算」写成事实，今年跑和明年跑必须一致。
var BuiltinEffectiveFrom = time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)

// BuiltinDisclosures 按固定顺序返回全部内置因子及其披露元数据来源。
func BuiltinDisclosures() []BuiltinDisclosure {
	out := make([]BuiltinDisclosure, 0, len(builtinFactorOrder))
	for _, m := range builtinFactorOrder {
		out = append(out, BuiltinDisclosure{Material: m, Factor: builtinReductionFactors[m]})
	}
	return out
}

