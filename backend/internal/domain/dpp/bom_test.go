package dpp

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newUPI builds a UPI from known-good constant inputs. It panics on error
// because a failing call means the test's own constants are wrong, not a domain
// behavior under test.
func newUPI(v string, l UPILevel) UPI {
	u, err := NewUPI(SchemeGS1DigitalLink, v, l)
	if err != nil {
		panic(err)
	}
	return u
}

// sampleBOM builds a two-item panel: 80g recycled PP (grade A, PFAS-free) + 20g
// virgin PET (grade B, with heavy metals). Used across derivation tests.
func sampleBOM() *ProductBOM {
	return &ProductBOM{
		UPI:         newUPI("https://trace.example.com/trace/P1", LevelItem),
		ProductName: "循环单元板",
		Items: []BOMItem{
			{MaterialClass: MatPP, MaterialName: "再生PP壳体", MassGrams: 80, RecycledContentPct: 100, Recyclability: GradeA, Origin: "RECYCLED"},
			{MaterialClass: MatPET, MaterialName: "原生PET内衬", MassGrams: 20, RecycledContentPct: 0, Recyclability: GradeB, Origin: "VIRGIN", Substances: []Substance{SubHeavyMetals}},
		},
	}
}

func TestComputeComposition_MaterialPctsExact(t *testing.T) {
	c, err := sampleBOM().ComputeComposition()
	require.NoError(t, err)
	assert.InDelta(t, 100.0, c.TotalMassGrams, 1e-9)
	assert.InDelta(t, 80.0, c.MaterialPcts[MatPP], 1e-9)
	assert.InDelta(t, 20.0, c.MaterialPcts[MatPET], 1e-9)
}

func TestComputeComposition_RecycledWeighted(t *testing.T) {
	// 80g @ 100% + 20g @ 0% => 80/100 = 80% mass-weighted recycled.
	c, err := sampleBOM().ComputeComposition()
	require.NoError(t, err)
	assert.InDelta(t, 80.0, c.RecycledContentPct, 1e-9)
}

func TestComputeComposition_WorstRecyclabilityBinding(t *testing.T) {
	// The panel's recyclability is bound by its least-recyclable component
	// (PET grade B), NOT the average. A mutant flipping the min-select to a
	// max-select would wrongly report A.
	c, err := sampleBOM().ComputeComposition()
	require.NoError(t, err)
	assert.Equal(t, GradeB, c.WorstRecyclability)
	assert.True(t, c.IsRecyclable())
}

func TestComputeComposition_SubstanceUnion(t *testing.T) {
	c, err := sampleBOM().ComputeComposition()
	require.NoError(t, err)
	assert.True(t, c.HasSubstance(SubHeavyMetals))
	assert.False(t, c.HasSubstance(SubPFAS))
	assert.Contains(t, c.Substances, SubHeavyMetals)
}

func TestComputeComposition_SingleItem(t *testing.T) {
	b := &ProductBOM{
		UPI: newUPI("https://trace.example.com/trace/S", LevelItem),
		Items: []BOMItem{
			{MaterialClass: MatPE, MassGrams: 50, RecycledContentPct: 60, Recyclability: GradeA},
		},
	}
	c, err := b.ComputeComposition()
	require.NoError(t, err)
	assert.InDelta(t, 60.0, c.RecycledContentPct, 1e-9)
	assert.Equal(t, GradeA, c.WorstRecyclability)
}

func TestComputeComposition_NoItemsError(t *testing.T) {
	b := &ProductBOM{UPI: newUPI("x", LevelItem), Items: nil}
	_, err := b.ComputeComposition()
	require.Error(t, err)
}

func TestComputeComposition_ZeroMassError(t *testing.T) {
	b := &ProductBOM{
		UPI:   newUPI("x", LevelItem),
		Items: []BOMItem{{MaterialClass: MatPP, MassGrams: 0, Recyclability: GradeA}},
	}
	_, err := b.ComputeComposition()
	require.Error(t, err)
}

func TestComputeComposition_NegativeMassError(t *testing.T) {
	b := &ProductBOM{
		UPI:   newUPI("x", LevelItem),
		Items: []BOMItem{{MaterialClass: MatPP, MassGrams: -5, Recyclability: GradeA}},
	}
	_, err := b.ComputeComposition()
	require.Error(t, err)
}

func TestValidate_CleanBOMNoIssues(t *testing.T) {
	b := &ProductBOM{
		UPI: newUPI("https://trace.example.com/trace/C", LevelItem),
		Items: []BOMItem{
			{MaterialClass: MatPP, MassGrams: 100, RecycledContentPct: 50, Recyclability: GradeA},
		},
	}
	assert.Empty(t, b.Validate())
}

func TestValidate_RejectsUnknownMaterialClass(t *testing.T) {
	b := &ProductBOM{
		UPI:   newUPI("x", LevelItem),
		Items: []BOMItem{{MaterialClass: MaterialClass("XY"), MassGrams: 10, Recyclability: GradeA}},
	}
	issues := b.Validate()
	require.NotEmpty(t, issues)
	assert.Contains(t, joinIssues(issues), "unknown material class")
}

func TestValidate_RejectsBadGrade(t *testing.T) {
	b := &ProductBOM{
		UPI:   newUPI("x", LevelItem),
		Items: []BOMItem{{MaterialClass: MatPP, MassGrams: 10, Recyclability: RecyclabilityGrade("Z")}},
	}
	issues := b.Validate()
	require.NotEmpty(t, issues)
	assert.Contains(t, joinIssues(issues), "not in A")
}

func TestValidate_RejectsRecycledOutOfRange(t *testing.T) {
	b := &ProductBOM{
		UPI:   newUPI("x", LevelItem),
		Items: []BOMItem{{MaterialClass: MatPP, MassGrams: 10, RecycledContentPct: 150, Recyclability: GradeA}},
	}
	issues := b.Validate()
	require.NotEmpty(t, issues)
	assert.Contains(t, joinIssues(issues), "out of [0,100]")
}

func TestValidate_RejectsMissingUPIAndEmptyItems(t *testing.T) {
	b := &ProductBOM{UPI: UPI{}, Items: nil}
	issues := b.Validate()
	assert.Contains(t, joinIssues(issues), "UPI is required")
	assert.Contains(t, joinIssues(issues), "at least one item")
}

func TestGrade_IsRecyclable(t *testing.T) {
	assert.True(t, GradeA.IsRecyclable())
	assert.True(t, GradeC.IsRecyclable())
	assert.False(t, GradeE.IsRecyclable())
	assert.False(t, GradeD.IsRecyclable())
	assert.False(t, RecyclabilityGrade("").Valid())
}

func joinIssues(issues []string) string {
	out := ""
	for _, i := range issues {
		out += i + "; "
	}
	return out
}
