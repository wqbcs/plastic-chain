package dppval

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// validDoc is a minimally-compliant EU DPP document (all baseline rules pass).
func validDoc() map[string]interface{} {
	return map[string]interface{}{
		"batch_no":             "BATCH-001",
		"material_type":        "rPET",
		"product_id":           "09506000134352", // EN 18219 GTIN
		"recycled_content_pct": 80.0,
		"carbon_footprint_kg":  12.5,
		"seal_hash":            "hmac-abc",
		"standard_version":     "EN 18222:2026",
	}
}

// TestValidDocPassesAll — the happy path: a compliant passport clears every rule.
func TestValidDocPassesAll(t *testing.T) {
	c := NewDefaultChecker()
	require.True(t, c.AllPassed(validDoc()))
	require.Empty(t, c.FailedRules(validDoc()))
}

// TestMissingRequiredField — mutation: deleting each required field must fail
// EXACTLY that field's rule (not silently pass — the fake-test trap).
func TestMissingRequiredField(t *testing.T) {
	c := NewDefaultChecker()
	for _, f := range []string{"batch_no", "material_type", "product_id"} {
		doc := validDoc()
		delete(doc, f)
		failed := c.FailedRules(doc)
		require.Len(t, failed, 1, "exactly one rule should fail after removing %s", f)
		require.Equal(t, "schema.required."+f, failed[0].ID)
		require.False(t, failed[0].Passed, "rule %s must fail when field %s absent", failed[0].ID, f)
	}
	// standard_version is a semantic (ESPR attribution) required field, not a schema field.
	doc := validDoc()
	delete(doc, "standard_version")
	failed := c.FailedRules(doc)
	require.Len(t, failed, 1)
	require.Equal(t, "semantic.standard_version", failed[0].ID)
	require.False(t, failed[0].Passed)
}

// TestRecycledContentOutOfRange — mutation: out-of-range recycled % must fail.
func TestRecycledContentOutOfRange(t *testing.T) {
	c := NewDefaultChecker()
	doc := validDoc()
	doc["recycled_content_pct"] = 150.0
	failed := c.FailedRules(doc)
	require.Len(t, failed, 1)
	require.Equal(t, "model.recycled_content_range", failed[0].ID)
	require.Contains(t, failed[0].Message, "out of range")

	doc = validDoc()
	doc["recycled_content_pct"] = -5.0
	failed = c.FailedRules(doc)
	require.Len(t, failed, 1)
	require.Equal(t, "model.recycled_content_range", failed[0].ID)
}

// TestCarbonNegative — mutation: negative carbon must fail non-neg rule.
func TestCarbonNegative(t *testing.T) {
	c := NewDefaultChecker()
	doc := validDoc()
	doc["carbon_footprint_kg"] = -1.0
	failed := c.FailedRules(doc)
	require.Len(t, failed, 1)
	require.Equal(t, "model.carbon_nonneg", failed[0].ID)
}

// TestEidasWithoutSeal — mutation: eIDAS layered on a missing HMAC seal is
// internally inconsistent and must not pass conformance.
func TestEidasWithoutSeal(t *testing.T) {
	c := NewDefaultChecker()
	doc := validDoc()
	doc["eidas_seal_hash"] = "eidas-xyz"
	require.True(t, c.AllPassed(doc), "eidas present WITH seal_hash is consistent")

	delete(doc, "seal_hash")
	failed := c.FailedRules(doc)
	require.Len(t, failed, 1)
	require.Equal(t, "semantic.eidas_consistency", failed[0].ID)
	require.Contains(t, failed[0].Message, "seal_hash")
}

// TestRuleInterfaces exercises ID() and Layer() for every concrete rule type.
func TestRuleInterfaces(t *testing.T) {
	// requiredFieldRule
	rf := &requiredFieldRule{id: "schema.required.batch_no", field: "batch_no"}
	require.Equal(t, "schema.required.batch_no", rf.ID())
	require.Equal(t, "schema", rf.Layer())

	// numericRangeRule
	nr := &numericRangeRule{id: "model.recycled_content_range", field: "recycled_content_pct", min: 0, max: 100}
	require.Equal(t, "model.recycled_content_range", nr.ID())
	require.Equal(t, "model", nr.Layer())

	// nonNegativeRule
	nn := &nonNegativeRule{id: "model.carbon_nonneg", field: "carbon_footprint_kg"}
	require.Equal(t, "model.carbon_nonneg", nn.ID())
	require.Equal(t, "model", nn.Layer())

	// eidasConsistencyRule
	ed := &eidasConsistencyRule{}
	require.Equal(t, "semantic.eidas_consistency", ed.ID())
	require.Equal(t, "semantic", ed.Layer())
}

// TestToFloat covers all supported numeric types and an invalid case.
func TestToFloat(t *testing.T) {
	v, ok := toFloat(float64(3.14))
	require.True(t, ok)
	require.Equal(t, 3.14, v)

	v, ok = toFloat(float32(2.5))
	require.True(t, ok)
	require.Equal(t, 2.5, v)

	v, ok = toFloat(int(42))
	require.True(t, ok)
	require.Equal(t, float64(42), v)

	v, ok = toFloat(int64(99))
	require.True(t, ok)
	require.Equal(t, float64(99), v)

	_, ok = toFloat("not-a-number")
	require.False(t, ok)
}

// TestEidasConsistencyRuleLayer specifically covers eidasConsistencyRule.Layer().
func TestEidasConsistencyRuleLayer(t *testing.T) {
	rule := &eidasConsistencyRule{}
	require.Equal(t, "semantic", rule.Layer())
}

// TestRequiredFieldWrongTypeOrEmpty — mutation: a required field that exists but
// is not a non-empty string (number / bool / nil / empty string) must fail that
// field's schema rule, not silently pass. The missing-key case is covered above;
// these are the type-mismatch branches.
func TestRequiredFieldWrongTypeOrEmpty(t *testing.T) {
	c := NewDefaultChecker()

	// exercise each field/type combination independently so the failing rule
	// stays attributable to that exact field.
	scenarios := []struct {
		field string
		value any
	}{
		{"batch_no", 123.0},
		{"batch_no", true},
		{"batch_no", nil},
		{"material_type", ""},
		{"product_id", false},
	}
	for _, sc := range scenarios {
		doc := validDoc()
		doc[sc.field] = sc.value
		failed := c.FailedRules(doc)
		require.Len(t, failed, 1, "field %q value %v should fail one rule", sc.field, sc.value)
		require.Equal(t, "schema.required."+sc.field, failed[0].ID)
		require.False(t, failed[0].Passed)
	}
}

// TestNumericFieldNonNumeric — mutation: an optional numeric field that is
// present but not a number (string / bool) must be rejected by its model rule,
// not coerced or treated as zero.
func TestNumericFieldNonNumeric(t *testing.T) {
	c := NewDefaultChecker()

	doc := validDoc()
	doc["recycled_content_pct"] = "80" // string instead of number
	failed := c.FailedRules(doc)
	require.Len(t, failed, 1)
	require.Equal(t, "model.recycled_content_range", failed[0].ID)

	doc = validDoc()
	doc["carbon_footprint_kg"] = true // bool instead of number
	failed = c.FailedRules(doc)
	require.Len(t, failed, 1)
	require.Equal(t, "model.carbon_nonneg", failed[0].ID)
}

// TestNumericRangeBoundaryInclusive — mutation: the inclusive endpoints 0 and
// 100 are valid, and a zero carbon footprint must satisfy the non-negative rule.
// Off-by-one on the boundary would wrongly reject legitimate passports.
func TestNumericRangeBoundaryInclusive(t *testing.T) {
	c := NewDefaultChecker()

	for _, boundary := range []float64{0.0, 100.0} {
		doc := validDoc()
		doc["recycled_content_pct"] = boundary
		require.True(t, c.AllPassed(doc), "recycled_content_pct=%v must be in range", boundary)
	}

	doc := validDoc()
	doc["carbon_footprint_kg"] = 0.0
	require.True(t, c.AllPassed(doc), "zero carbon footprint must be non-negative")
}

// TestEidasPresentButSealHashEmpty — mutation: an eIDAS seal hash present while
// the underlying HMAC seal_hash is an empty string is internally inconsistent
// and must fail the eIDAS consistency rule (absent seal is the only accepted
// fallback).
func TestEidasPresentButSealHashEmpty(t *testing.T) {
	c := NewDefaultChecker()
	doc := validDoc()
	doc["eidas_seal_hash"] = "eidas-xyz"
	doc["seal_hash"] = ""

	failed := c.FailedRules(doc)
	require.Len(t, failed, 1)
	require.Equal(t, "semantic.eidas_consistency", failed[0].ID)
	require.Contains(t, failed[0].Message, "seal_hash")
}
