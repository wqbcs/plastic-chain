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
