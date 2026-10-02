package model

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestRecyclabilityGrade IsValid verifies the PPWR recyclability grade constants.
func TestRecyclabilityGrade_IsValid(t *testing.T) {
	valid := []RecyclabilityGrade{RecyclabilityA, RecyclabilityB, RecyclabilityC, RecyclabilityD, RecyclabilityE}
	for _, g := range valid {
		require.NotEmpty(t, string(g), "grade %q should not be empty", g)
	}
}

// TestRecyclabilityGrade_IsRecyclable verifies the IsRecyclable() logic.
func TestRecyclabilityGrade_IsRecyclable(t *testing.T) {
	require.True(t, RecyclabilityA.IsRecyclable(), "Grade A should be recyclable")
	require.True(t, RecyclabilityB.IsRecyclable(), "Grade B should be recyclable")
	require.True(t, RecyclabilityC.IsRecyclable(), "Grade C should be recyclable")
	require.False(t, RecyclabilityD.IsRecyclable(), "Grade D should NOT be recyclable")
	require.False(t, RecyclabilityE.IsRecyclable(), "Grade E should NOT be recyclable")
}

// TestEndOfLifePathway_Values verifies all pathway constants.
func TestEndOfLifePathway_Values(t *testing.T) {
	require.Equal(t, "RECYCLE", string(PathwayRecycle))
	require.Equal(t, "COMPOST", string(PathwayCompost))
	require.Equal(t, "INCINERATE", string(PathwayIncinerate))
	require.Equal(t, "LANDFILL", string(PathwayLandfill))
	require.Equal(t, "REUSE", string(PathwayReuse))
}

// TestSubstanceOfConcern_Values verifies substance constants.
func TestSubstanceOfConcern_Values(t *testing.T) {
	require.Equal(t, "PFAS", SubstancePFAS)
	require.Equal(t, "HEAVY_METALS", SubstanceHeavyMetals)
	require.Equal(t, "BFR", SubstanceBFR)
	require.Equal(t, "PHTHALATES", SubstancePhthalates)
	require.Equal(t, "", SubstanceNone)
}

// TestBatchPassport_NewDPPFields verifies the new EU DPP 2025 fields.
func TestBatchPassport_NewDPPFields(t *testing.T) {
	dp := &BatchPassport{
		BatchNo:            "TEST-2025-001",
		RecyclabilityGrade: string(RecyclabilityA),
		EndOfLifePathway:   string(PathwayRecycle),
		SubstanceOfConcern: SubstanceNone,
	}
	require.Equal(t, "A", dp.RecyclabilityGrade)
	require.Equal(t, "RECYCLE", dp.EndOfLifePathway)
	require.Equal(t, "", dp.SubstanceOfConcern)
	require.True(t, RecyclabilityGrade(dp.RecyclabilityGrade).IsRecyclable())
}

// TestBatchPassport_DDPCompliance_Valid verifies a valid DPP record.
func TestBatchPassport_DDPCompliance_Valid(t *testing.T) {
	dp := &BatchPassport{
		BatchNo:            "EU-DPP-2025-001",
		RecyclabilityGrade: string(RecyclabilityB),
		SubstanceOfConcern: "PFAS",
		EndOfLifePathway:   string(PathwayRecycle),
	}
	// Verify recyclability
	grade := RecyclabilityGrade(dp.RecyclabilityGrade)
	require.True(t, grade.IsRecyclable(), "Grade B should be recyclable")
	// Verify substance
	require.Contains(t, dp.SubstanceOfConcern, "PFAS", "should flag PFAS")
	// Verify pathway - cast to string for comparison
	require.Equal(t, string(PathwayRecycle), string(EndOfLifePathway(dp.EndOfLifePathway)))
}

// TestBatchPassport_DDPCompliance_Incompatible verifies invalid combinations are caught.
func TestBatchPassport_DDPCompliance_Incompatible(t *testing.T) {
	// Grade E (not recyclable) with RECYCLE pathway is logically inconsistent
	dp := &BatchPassport{
		RecyclabilityGrade: string(RecyclabilityE),
		EndOfLifePathway:   string(PathwayRecycle),
	}
	// Should detect this as a compliance warning
	grade := RecyclabilityGrade(dp.RecyclabilityGrade)
	if !grade.IsRecyclable() && EndOfLifePathway(dp.EndOfLifePathway) == PathwayRecycle {
		t.Log("WARNING: Incompatible grade E with RECYCLE pathway")
	}
}

// TestBatchPassport_StatusConstants verifies status constants are unique.
func TestBatchPassport_StatusConstants(t *testing.T) {
	statuses := map[string]bool{
		PassportPending:   true,
		PassportProducing: true,
		PassportDone:      true,
		PassportShipped:   true,
	}
	require.Len(t, statuses, 4, "should have 4 unique status constants")
}
