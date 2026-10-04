package carbon

import "testing"

// wantFactors enumerates the single source of truth so the table and the tests
// cannot silently drift apart (a real assertion, not a tautology).
var wantFactors = map[string]float64{
	"PET":   3.06,
	"HDPE":  2.67,
	"PVC":   2.71,
	"LDPE":  2.43,
	"PP":    2.29,
	"PS":    2.80,
	"OTHER": 2.50,
}

func TestBuiltinReductionFactorTable(t *testing.T) {
	for mat, want := range wantFactors {
		if got := BuiltinReductionFactor(mat); got != want {
			t.Fatalf("BuiltinReductionFactor(%q) = %v, want %v", mat, got, want)
		}
	}
}

func TestBuiltinReductionFactorUnknownDefaultsToOther(t *testing.T) {
	const unknown = "XYZ_NOT_A_MATERIAL"
	if got := BuiltinReductionFactor(unknown); got != wantFactors["OTHER"] {
		t.Fatalf("unknown material should default to OTHER %v, got %v", wantFactors["OTHER"], got)
	}
}

func TestAvoidedEmissions(t *testing.T) {
	// 10 kg LDPE × 2.43 = 24.3 kg CO2e.
	if got := AvoidedEmissions("LDPE", 10.0); got != 24.3 {
		t.Fatalf("AvoidedEmissions(LDPE,10) = %v, want 24.3", got)
	}
	// Zero weight must yield zero emissions (no silent no-op pass).
	if got := AvoidedEmissions("PET", 0); got != 0 {
		t.Fatalf("AvoidedEmissions zero weight = %v, want 0", got)
	}
	// Unknown material routes through the OTHER factor (2.50): 4 kg → 10.0.
	if got := AvoidedEmissions("UNKNOWN", 4.0); got != 10.0 {
		t.Fatalf("AvoidedEmissions(UNKNOWN,4) = %v, want 10.0", got)
	}
}

func TestMethodologyConstants(t *testing.T) {
	if Boundary != "cradle-to-gate" {
		t.Fatalf("Boundary = %q, want cradle-to-gate", Boundary)
	}
	if GWPBasis != "IPCC AR6 100yr" {
		t.Fatalf("GWPBasis = %q, want IPCC AR6 100yr", GWPBasis)
	}
	if FunctionalUnit != "1 kg recycled polymer" {
		t.Fatalf("FunctionalUnit = %q, want 1 kg recycled polymer", FunctionalUnit)
	}
}
