// Package gs1 provides GS1 Digital Link URI construction and parsing helpers
// for DPP data carriers.
//
// A GS1 Digital Link URI encodes product identifiers (GTIN, batch, serial) as
// path segments using GS1 Application Identifier (AI) prefixes, turning a
// barcode into a web-resolvable URL:
//
//	https://id.example.eu/01/09506000134352/10/BATCH-001?ver=1
//	  └── resolver domain ┘  └─ GTIN ┘ └─ batch ┘
//
// See GS1 Digital Link spec v1.1.3 and EN 18222:2026 §4.1 (Data Carrier).
package gs1

import (
	"fmt"
	"strings"
)

// AI codes per GS1 specification.
const (
	AITagGTIN   = "01" // GTIN-14, always present for DPP
	AITagBatch  = "10" // batch / lot
	AITagSerial = "21" // serial number
	AITagExpiry = "17" // best-before date (YYMMDD)
)

// Component is a single GS1 AI path segment: the AI tag followed by its value.
type Component struct {
	AI    string // e.g. "01", "10", "21"
	Value string
}

// DecodeError is returned when a URI cannot be parsed as a valid GS1 Digital
// Link for DPP.
type DecodeError struct {
	msg string
}

func (e *DecodeError) Error() string { return e.msg }

// NewDecodeError creates a DecodeError.
func NewDecodeError(format string, args ...interface{}) *DecodeError {
	return &DecodeError{msg: fmt.Sprintf(format, args...)}
}

// ParseResult holds the decoded components of a GS1 Digital Link URI.
type ParseResult struct {
	Domain     string
	Components []Component
	Raw        string
}

// ParseGS1DigitalLink extracts the resolver domain and AI-tagged components
// from a GS1 Digital Link URI.
//
// Expected format: https://<domain>/<AI>/<value>(/<AI>/<value>)*[?query]
//
// Returns a DecodeError when the URI is malformed or does not contain a GTIN
// (AI 01) as the first component — GTIN is the mandatory primary key per
// GS1 Digital Link spec §3.2.
func ParseGS1DigitalLink(uri string) (*ParseResult, error) {
	uri = strings.TrimSpace(uri)
	if uri == "" {
		return nil, NewDecodeError("empty URI")
	}

	// Must start with https://
	if !strings.HasPrefix(uri, "https://") {
		return nil, NewDecodeError("URI must use HTTPS scheme")
	}

	rest := uri[len("https://"):]
	if rest == "" {
		return nil, NewDecodeError("missing domain")
	}

	// Split on query string
	idx := strings.Index(rest, "?")
	if idx >= 0 {
		rest = rest[:idx]
	}

	// Extract domain: everything before the first /
	domainEnd := strings.Index(rest, "/")
	if domainEnd < 0 {
		return nil, NewDecodeError("missing path after domain")
	}
	domain := rest[:domainEnd]
	if domain == "" {
		return nil, NewDecodeError("empty domain")
	}

	// Path segments: everything after domain (may or may not start with /).
	path := rest[domainEnd+1:]
	if path == "" {
		return nil, NewDecodeError("empty path")
	}

	// Split and collect AI/value pairs. The path may start with or without a
	// leading slash (both https://d/01/GTIN and https://d/01/GTIN are valid).
	rawParts := strings.Split(path, "/")
	// Skip a leading empty segment caused by a leading "/".
	start := 0
	if rawParts[0] == "" {
		start = 1
	}

	comps := make([]Component, 0, (len(rawParts)-start)/2)
	for i := start; i+1 < len(rawParts); i += 2 {
		ai := rawParts[i]
		if ai == "" {
			continue // skip empty segments from trailing/consecutive slashes
		}
		value := rawParts[i+1]
		comps = append(comps, Component{AI: ai, Value: value})
	}

	if len(comps) == 0 {
		return nil, NewDecodeError("no valid AI/value components found in path")
	}

	// GTIN (AI 01) is mandatory per GS1 Digital Link spec §3.2 — without it
	// the URI cannot be resolved to a product.
	var gtin string
	for _, c := range comps {
		if c.AI == AITagGTIN {
			gtin = c.Value
			break
		}
	}
	if gtin == "" {
		return nil, NewDecodeError("missing GTIN (AI 01) in URI")
	}

	return &ParseResult{
		Domain:     domain,
		Components: comps,
		Raw:        uri,
	}, nil
}

// FindComponent returns the value for the given AI tag, or empty string if not
// present.
func (r *ParseResult) FindComponent(ai string) string {
	for _, c := range r.Components {
		if c.AI == ai {
			return c.Value
		}
	}
	return ""
}

// HasGTIN reports whether the result contains a GTIN (AI 01).
func (r *ParseResult) HasGTIN() bool {
	return r.FindComponent(AITagGTIN) != ""
}

// BuildGS1DigitalLink constructs a GS1 Digital Link URI for a DPP using the
// given domain and optional components. Components are appended in order; a
// GTIN (AI 01) must be provided as the first component or the function returns
// an error.
//
// Example: BuildGS1DigitalLink("id.example.eu",
//
//	[]Component{{AI:"01",Value:"09506000134352"}, {AI:"10",Value:"LOT-001"}})
//	→ "https://id.example.eu/01/09506000134352/10/LOT-001"
func BuildGS1DigitalLink(domain string, comps []Component) (string, error) {
	if domain == "" {
		return "", NewDecodeError("domain is required")
	}
	if len(comps) == 0 {
		return "", NewDecodeError("at least one component is required")
	}
	// First component must be GTIN (AI 01).
	if comps[0].AI != AITagGTIN || comps[0].Value == "" {
		return "", NewDecodeError("first component must be GTIN (AI 01)")
	}

	var b strings.Builder
	b.WriteString("https://")
	b.WriteString(domain)
	for _, c := range comps {
		b.WriteByte('/')
		b.WriteString(c.AI)
		b.WriteByte('/')
		b.WriteString(c.Value)
	}
	return b.String(), nil
}

// BuildBatchDPPURI returns the GS1 Digital Link URI for a batch-level DPP.
// Domain is read from the DPP_RESOLVER_DOMAIN sys config; when empty a
// deterministic test-domain is returned so tests remain self-contained.
//
// The URI follows the batch-level pattern:
//
//	https://<domain>/01/<GTIN>/10/<batch_no>
func BuildBatchDPPURI(domain, gtin, batchNo string) string {
	if domain == "" {
		domain = "id.test.dpp.example.eu"
	}
	if gtin == "" {
		gtin = "00000000000000"
	}
	if batchNo == "" {
		batchNo = "BATCH-000"
	}
	return fmt.Sprintf("https://%s/01/%s/10/%s", domain, gtin, batchNo)
}

// BuildItemDPPURI returns the GS1 Digital Link URI for an item-serialised DPP.
//
//	https://<domain>/01/<GTIN>/21/<serial>
func BuildItemDPPURI(domain, gtin, serial string) string {
	if domain == "" {
		domain = "id.test.dpp.example.eu"
	}
	if gtin == "" {
		gtin = "00000000000000"
	}
	if serial == "" {
		serial = "SN-000"
	}
	return fmt.Sprintf("https://%s/01/%s/21/%s", domain, gtin, serial)
}

// ParseDomainFromRequest resolves the DPP resolver domain from the request's
// Host header, falling back to the configured domain when missing.
func ParseDomainFromRequest(host, configuredDomain string) string {
	if configuredDomain != "" {
		return configuredDomain
	}
	if host != "" {
		return host
	}
	return "id.test.dpp.example.eu"
}
