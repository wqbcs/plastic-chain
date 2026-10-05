package dpp

import (
	"fmt"
	"sort"
)

// MaterialClass is the campus-relevant polymer taxonomy. It mirrors the set in
// service/bom and model (PE/PP/PET/...) but is declared locally so domain/dpp
// stays free of a dependency on the in-memory enterprise BOM service (no import
// cycle, no DB import). Soft-plastics on campus are overwhelmingly PP/PE/PET.
type MaterialClass string

const (
	MatPE    MaterialClass = "PE"
	MatPP    MaterialClass = "PP"
	MatPET   MaterialClass = "PET"
	MatPS    MaterialClass = "PS"
	MatPVC   MaterialClass = "PVC"
	MatABS   MaterialClass = "ABS"
	MatPC    MaterialClass = "PC"
	MatPA    MaterialClass = "PA"
	MatPLA   MaterialClass = "PLA"
	MatOther MaterialClass = "OTHER"
)

// Valid reports whether m is a recognized material class.
func (m MaterialClass) Valid() bool {
	switch m {
	case MatPE, MatPP, MatPET, MatPS, MatPVC, MatABS, MatPC, MatPA, MatPLA, MatOther:
		return true
	}
	return false
}

// RecyclabilityGrade is the PPWR / EN 18219 recyclability classification (A–E),
// aligned with model.RecyclabilityGrade. A = fully recyclable, E = not
// recyclable. Order matters: A is best, E is worst.
type RecyclabilityGrade string

const (
	GradeA RecyclabilityGrade = "A" // fully recyclable
	GradeB RecyclabilityGrade = "B" // mostly recyclable
	GradeC RecyclabilityGrade = "C" // recyclable with conditions
	GradeD RecyclabilityGrade = "D" // poorly recyclable
	GradeE RecyclabilityGrade = "E" // not recyclable
)

// gradeRank orders grades worst→best for min-selection. E (0) … A (4).
var gradeRank = map[RecyclabilityGrade]int{GradeE: 0, GradeD: 1, GradeC: 2, GradeB: 3, GradeA: 4}

// Valid reports whether g is a grade in A–E.
func (g RecyclabilityGrade) Valid() bool {
	_, ok := gradeRank[g]
	return ok
}

// IsRecyclable mirrors the ESPR threshold: A/B/C meet the minimum recycling bar.
func (g RecyclabilityGrade) IsRecyclable() bool {
	return g == GradeA || g == GradeB || g == GradeC
}

// Substance is a regulated-substance declaration per material item (ESPR Annex
// III / Catena-X chemical_material_passport vocabulary). Empty slice = clean.
type Substance string

const (
	SubPFAS        Substance = "PFAS"
	SubHeavyMetals Substance = "HEAVY_METALS"
	SubBFR         Substance = "BFR"        // brominated flame retardants
	SubPhthalates  Substance = "PHTHALATES"
)

// BOMItem is one line of the structured bill of materials — the physical
// constitution of a single circular panel. Per-item recyclability + substance
// declarations are the verifiable material truth behind the 履历's
// anti-greenwashing claims: a panel "made of recycled PP, PFAS-free, grade A"
// is a claim only this data can substantiate.
type BOMItem struct {
	MaterialClass      MaterialClass      `json:"material_class"`
	MaterialName       string             `json:"material_name"`
	MassGrams          float64            `json:"mass_grams"`
	RecycledContentPct float64            `json:"recycled_content_pct"` // 0–100
	Recyclability      RecyclabilityGrade `json:"recyclability"`
	Substances         []Substance        `json:"substances,omitempty"` // empty = none declared
	Origin             string             `json:"origin"`              // VIRGIN / RECYCLED / BIO
}

// ProductBOM is the structured BOM for one product, keyed by its UPI. It is the
// product-level (granular) counterpart to the batch-level BatchPassport: the
// passport reports batch composition; the BOM reports the item's own parts.
type ProductBOM struct {
	UPI         UPI       `json:"upi"`
	ProductName string    `json:"product_name"`
	Items       []BOMItem `json:"items"`
}

// Composition is the derived, mass-weighted summary of a ProductBOM. It is what
// the 履历 page renders as the trustable material truth.
type Composition struct {
	TotalMassGrams     float64                  `json:"total_mass_grams"`
	MaterialPcts       map[MaterialClass]float64 `json:"material_pcts"`       // mass %
	RecycledContentPct float64                  `json:"recycled_content_pct"` // mass-weighted
	WorstRecyclability RecyclabilityGrade        `json:"worst_recyclability"`  // binding constraint
	Substances         []Substance              `json:"substances"`          // union, deduped
}

// ComputeComposition derives the mass-weighted summary. It returns an error if
// the BOM has no items or zero/negative total mass (a BOM that cannot be
// summarized is not a valid material declaration). The derivation is pure: no
// DB, no registry.
func (b *ProductBOM) ComputeComposition() (Composition, error) {
	if len(b.Items) == 0 {
		return Composition{}, fmt.Errorf("dpp: BOM has no items")
	}
	total := 0.0
	for _, it := range b.Items {
		if it.MassGrams < 0 {
			return Composition{}, fmt.Errorf("dpp: negative mass for item %q", it.MaterialName)
		}
		total += it.MassGrams
	}
	if total <= 0 {
		return Composition{}, fmt.Errorf("dpp: BOM total mass is zero")
	}
	pcts := map[MaterialClass]float64{}
	recycledMass := 0.0
	worst := GradeA
	subSet := map[Substance]bool{}
	for _, it := range b.Items {
		pcts[it.MaterialClass] += (it.MassGrams / total) * 100.0
		if it.RecycledContentPct > 0 {
			recycledMass += it.MassGrams * (it.RecycledContentPct / 100.0)
		}
		if r, ok := gradeRank[it.Recyclability]; ok {
			// A product is only as recyclable as its least-recyclable part:
			// keep the minimum rank (= worst grade).
			if gradeRank[worst] > r {
				worst = it.Recyclability
			}
		}
		for _, s := range it.Substances {
			subSet[s] = true
		}
	}
	subs := make([]Substance, 0, len(subSet))
	for s := range subSet {
		subs = append(subs, s)
	}
	sort.Slice(subs, func(i, j int) bool { return subs[i] < subs[j] })
	return Composition{
		TotalMassGrams:     total,
		MaterialPcts:       pcts,
		RecycledContentPct: (recycledMass / total) * 100.0,
		WorstRecyclability: worst,
		Substances:         subs,
	}, nil
}

// Validate runs the EN 18219 / ESPR baseline checks on the BOM: every item must
// have a known material class, positive mass, a recyclability grade in A–E, and
// recycled % within [0,100]. It returns a list of human-readable issues; an
// empty list means conformant. Optional fields (empty substances = clean) do
// NOT trigger issues — only the mandatory structural invariants do.
func (b *ProductBOM) Validate() []string {
	var issues []string
	if b.UPI.Value == "" {
		issues = append(issues, "UPI is required")
	}
	if len(b.Items) == 0 {
		issues = append(issues, "BOM must have at least one item")
	}
	for i, it := range b.Items {
		label := fmt.Sprintf("item[%d] %s", i, it.MaterialName)
		if !it.MaterialClass.Valid() {
			issues = append(issues, fmt.Sprintf("%s: unknown material class %q", label, it.MaterialClass))
		}
		if it.MassGrams <= 0 {
			issues = append(issues, fmt.Sprintf("%s: mass must be > 0", label))
		}
		if !it.Recyclability.Valid() {
			issues = append(issues, fmt.Sprintf("%s: recyclability grade %q not in A–E", label, it.Recyclability))
		}
		if it.RecycledContentPct < 0 || it.RecycledContentPct > 100 {
			issues = append(issues, fmt.Sprintf("%s: recycled_content_pct %.2f out of [0,100]", label, it.RecycledContentPct))
		}
	}
	return issues
}

// HasSubstance reports whether the composition contains a given regulated
// substance (union across items). Used by the 履历 page to surface warnings.
func (c Composition) HasSubstance(s Substance) bool {
	for _, x := range c.Substances {
		if x == s {
			return true
		}
	}
	return false
}

// IsRecyclable reports whether the product meets the ESPR minimum recycling bar
// (its worst component is A/B/C). A panel is only as recyclable as its least
// recyclable part.
func (c Composition) IsRecyclable() bool {
	return c.WorstRecyclability.IsRecyclable()
}
