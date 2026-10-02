// Package dppval implements a scoped Digital Product Passport (DPP)
// conformance checker. It is a deliberate, idiomatic Go port of the
// structural/semantic layers of the open-source `dppvalidator` project
// (ARTISO, Python) — which models DPP validation as seven layers:
// schema / model / semantic / jsonld / vocabulary / plugin / signature.
//
// We do NOT reimplement the full SHACL/jsonld layers (those need an RDF
// stack); instead we ship the UNTP/ESPR *baseline* rules that every
// compliant passport must satisfy, and expose them as a CI/local gate so a
// passport that would fail EU ESPR 2024/1781 or UNTP cannot be registered.
//
// Rules operate on a generic DPP document (map[string]interface{}), so the
// same checker validates both the flat BatchPassportView serialization and
// the JSON-LD output — no drift between the two representations.
//
// Reference: https://github.com/artiso-ai/dppvalidator (MIT). Layer mapping
// is documented per rule via the Layer() method.
package dppval

import "fmt"

// RuleResult is the outcome of running one conformance rule against a document.
type RuleResult struct {
	ID      string // stable rule id, e.g. "schema.required.batch_no"
	Layer   string // dppvalidator layer: schema / model / semantic / ...
	Passed  bool
	Message string
}

// Rule is one conformance check.
type Rule interface {
	ID() string
	Layer() string
	Check(doc map[string]interface{}) RuleResult
}

// Checker runs a set of rules against a DPP document.
type Checker struct {
	rules []Rule
}

// NewDefaultChecker returns the UNTP/ESPR baseline rule set (dppvalidator
// layers 1–2: schema presence + model/semantic basics). It is the minimum
// gate for a registrable EU DPP.
func NewDefaultChecker() *Checker {
	return &Checker{rules: []Rule{
		&requiredFieldRule{id: "schema.required.batch_no", field: "batch_no"},
		&requiredFieldRule{id: "schema.required.material_type", field: "material_type"},
		&requiredFieldRule{id: "schema.required.product_id", field: "product_id"},
		&numericRangeRule{id: "model.recycled_content_range", field: "recycled_content_pct", min: 0, max: 100},
		&nonNegativeRule{id: "model.carbon_nonneg", field: "carbon_footprint_kg"},
		&eidasConsistencyRule{},
		&requiredFieldRule{id: "semantic.standard_version", field: "standard_version"},
	}}
}

// Check runs every rule and returns the full result set (order stable).
func (c *Checker) Check(doc map[string]interface{}) []RuleResult {
	out := make([]RuleResult, 0, len(c.rules))
	for _, r := range c.rules {
		out = append(out, r.Check(doc))
	}
	return out
}

// AllPassed reports whether every rule passed.
func (c *Checker) AllPassed(doc map[string]interface{}) bool {
	for _, r := range c.Check(doc) {
		if !r.Passed {
			return false
		}
	}
	return true
}

// FailedRules returns only the rules that did not pass.
func (c *Checker) FailedRules(doc map[string]interface{}) []RuleResult {
	var failed []RuleResult
	for _, r := range c.Check(doc) {
		if !r.Passed {
			failed = append(failed, r)
		}
	}
	return failed
}

// ---------------------------------------------------------------------------
// Rule implementations (port of dppvalidator layers 1–2)
// ---------------------------------------------------------------------------

// requiredFieldRule (layer: schema) — a top-level field must be a non-empty string.
type requiredFieldRule struct {
	id    string
	field string
}

func (r *requiredFieldRule) ID() string    { return r.id }
func (r *requiredFieldRule) Layer() string { return "schema" }
func (r *requiredFieldRule) Check(doc map[string]interface{}) RuleResult {
	v, ok := doc[r.field]
	if !ok {
		return RuleResult{ID: r.id, Layer: "schema", Passed: false, Message: fmt.Sprintf("missing required field %q", r.field)}
	}
	s, ok := v.(string)
	if !ok || s == "" {
		return RuleResult{ID: r.id, Layer: "schema", Passed: false, Message: fmt.Sprintf("field %q must be a non-empty string", r.field)}
	}
	return RuleResult{ID: r.id, Layer: "schema", Passed: true}
}

// numericRangeRule (layer: model) — a numeric field must fall within [min,max].
type numericRangeRule struct {
	id    string
	field string
	min   float64
	max   float64
}

func (r *numericRangeRule) ID() string    { return r.id }
func (r *numericRangeRule) Layer() string { return "model" }
func (r *numericRangeRule) Check(doc map[string]interface{}) RuleResult {
	v, ok := doc[r.field]
	if !ok {
		// Optional numeric field: absence is allowed (range only constrains presence).
		return RuleResult{ID: r.id, Layer: "model", Passed: true, Message: "field absent (optional)"}
	}
	f, ok := toFloat(v)
	if !ok {
		return RuleResult{ID: r.id, Layer: "model", Passed: false, Message: fmt.Sprintf("field %q is not numeric", r.field)}
	}
	if f < r.min || f > r.max {
		return RuleResult{ID: r.id, Layer: "model", Passed: false, Message: fmt.Sprintf("field %q=%.4g out of range [%.4g,%.4g]", r.field, f, r.min, r.max)}
	}
	return RuleResult{ID: r.id, Layer: "model", Passed: true}
}

// nonNegativeRule (layer: model) — a numeric field must be >= 0.
type nonNegativeRule struct {
	id    string
	field string
}

func (r *nonNegativeRule) ID() string    { return r.id }
func (r *nonNegativeRule) Layer() string { return "model" }
func (r *nonNegativeRule) Check(doc map[string]interface{}) RuleResult {
	v, ok := doc[r.field]
	if !ok {
		return RuleResult{ID: r.id, Layer: "model", Passed: true, Message: "field absent (optional)"}
	}
	f, ok := toFloat(v)
	if !ok {
		return RuleResult{ID: r.id, Layer: "model", Passed: false, Message: fmt.Sprintf("field %q is not numeric", r.field)}
	}
	if f < 0 {
		return RuleResult{ID: r.id, Layer: "model", Passed: false, Message: fmt.Sprintf("field %q=%.4g must be >= 0", r.field, f)}
	}
	return RuleResult{ID: r.id, Layer: "model", Passed: true}
}

// eidasConsistencyRule (layer: semantic) — eIDAS is a layer ON TOP of the HMAC
// seal; an eIDAS seal without the underlying HMAC seal_hash is internally
// inconsistent and must not pass conformance.
type eidasConsistencyRule struct{}

func (r *eidasConsistencyRule) ID() string    { return "semantic.eidas_consistency" }
func (r *eidasConsistencyRule) Layer() string { return "semantic" }
func (r *eidasConsistencyRule) Check(doc map[string]interface{}) RuleResult {
	eidas, eOK := doc["eidas_seal_hash"]
	if !eOK {
		return RuleResult{ID: r.ID(), Layer: "semantic", Passed: true, Message: "eidas_seal_hash absent (optional)"}
	}
	es, _ := eidas.(string)
	if es == "" {
		return RuleResult{ID: r.ID(), Layer: "semantic", Passed: true, Message: "eidas_seal_hash empty (optional)"}
	}
	seal, sOK := doc["seal_hash"]
	ss, _ := seal.(string)
	if !sOK || ss == "" {
		return RuleResult{ID: r.ID(), Layer: "semantic", Passed: false, Message: "eidas_seal_hash present but seal_hash (HMAC) missing — eIDAS must layer on HMAC"}
	}
	return RuleResult{ID: r.ID(), Layer: "semantic", Passed: true}
}

// toFloat coerces the JSON-decoded numeric (float64 / int / json.Number-ish)
// into float64. DPP docs are produced by json.Marshal, so values are float64.
func toFloat(v interface{}) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}
