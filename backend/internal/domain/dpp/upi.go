// Package dpp models the Digital Product Passport data shape for 塑链's campus
// circular-plastics platform, aligned to EN 18219:2026 (Unique Product
// Identifier) and the surrounding CEN-CENELEC JTC 24 family, while borrowing
// the DPP core shape from UNTP (UN/CEFACT) and the substance/BOM depth from
// Catena-X. It is deliberately a MODELING-ONLY layer:
//
//   - No database import. The types are pure value objects + derivation
//     functions, so they serialize cleanly to JSON / JSON-LD for a DPP and can
//     be unit-tested without GORM or any I/O.
//   - No registry integration. EN 18219 explicitly permits SELF-ISSUED
//     identifiers within any of its five allowed schemes, so 塑链 mints its own
//     UPItoday (campus panels have no GS1 GTIN) and remains standards-aligned
//     and registry-free. This is the project's standing "面向未来的数据形态"
//     guard (v3 plan §3 P2-1): we model the future-proof data shape, we do NOT
//     wire a regulatory registry.
//
// Borrowed references (credited, Apache-2.0 / CC-BY-4.0 where embeddable):
//   - GS1 Digital Link resolver linkset schema (ref.gs1.org, Apache-2.0) — the
//     "one code, many audiences" carrier used for the 履历可分享 flywheel.
//   - OpenDPP/opendpp-interop (Apache-2.0) — EN 18223 compressed/expanded +
//     CIRPASS-2 registry-pointer schemas; the practical stand-in for the
//     closed CEN EN 18xxx texts.
//   - UNTP ProductPassport (GPL-3.0, field list only) + Catena-X
//     chemical_material_passport (CC-BY-4.0) — DPP core + substance vocabulary.
package dpp

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// UPIScheme enumerates the five identifier carriers permitted by EN 18219:2026
// for a Unique Product Identifier (UPI). EN 18219 does NOT mandate a single
// registry; it explicitly permits self-issued identifiers within any of these
// schemes. That is the technical/legal basis for 塑链 minting its own UPIs while
// staying standards-aligned and registry-free.
type UPIScheme string

const (
	// SchemeGS1DigitalLink — GS1 Digital Link (web-based). One code resolves to
	// different content per audience via a resolver / linkset. Primary carrier
	// for 塑链: resolver-ready and the spine of the 履历可分享 flywheel.
	SchemeGS1DigitalLink UPIScheme = "GS1_DIGITAL_LINK"
	// SchemeENIEC61406 — EN IEC 61406 Identification Link (direct, offline-capable).
	SchemeENIEC61406 UPIScheme = "EN_IEC_61406"
	// SchemeDIDv1 — W3C Decentralized Identifier v1.0 (self-sovereign, no registry).
	SchemeDIDv1 UPIScheme = "DID_V1"
	// SchemeRFID2D — RFID / 2D data carrier per ISO/IEC (physical tag encoding).
	SchemeRFID2D UPIScheme = "RFID_2D"
	// SchemeDOI — Digital Object Identifier per ISO 26324.
	SchemeDOI UPIScheme = "DOI"
)

// knownSchemes is the closed set of EN 18219 carriers. Unknown schemes are
// rejected at construction so a malformed UPI can never be persisted.
var knownSchemes = map[UPIScheme]bool{
	SchemeGS1DigitalLink: true,
	SchemeENIEC61406:     true,
	SchemeDIDv1:          true,
	SchemeRFID2D:         true,
	SchemeDOI:            true,
}

// UPILevel is the granularity at which a UPI is assigned (EN 18219 §granularity).
type UPILevel string

const (
	LevelModel UPILevel = "MODEL" // product model / type
	LevelBatch UPILevel = "BATCH" // production batch
	LevelItem  UPILevel = "ITEM"  // individual serialized item
)

// UPI is a typed Unique Product Identifier per EN 18219. It stores only the
// identifier value, the scheme that interprets it, and its granularity. There is
// deliberately NO registry pointer: self-issued identifiers are permitted, so
// 塑链 persists the identifier, not a third-party handle.
type UPI struct {
	Scheme UPIScheme `json:"scheme"`
	Value  string    `json:"value"`
	Level  UPILevel  `json:"level"`
}

// Audience distinguishes who scans / resolves a UPI. This is the "one code, many
// audiences" spine of GS1 Digital Link and the 履历可分享 flywheel: the same
// physical QR serves a consumer (履历 story) and a regulator (DPP data) without
// two codes.
type Audience string

const (
	AudienceConsumer  Audience = "CONSUMER"  // → 履历 trace page
	AudienceRegulator Audience = "REGULATOR" // → DPP data endpoint (future)
)

// gs1AIPath / gs1AIQuery detect a GS1 Application Identifier token (2–4 digit
// numeric code, e.g. 01 GTIN, 8004 GIAI, 8017 IMIN) in a URI path (/01/) or
// query (?01=). Their presence is what makes a web identifier a STRICT GS1
// Digital Link rather than a self-hosted resolver link.
var (
	gs1AIPath  = regexp.MustCompile(`/(?:[0-9]{2}|[0-9]{3,4})/`)
	gs1AIQuery = regexp.MustCompile(`[?&][0-9]{2,4}=`)
)

// NewUPI constructs and validates a UPI. It rejects unknown schemes and empty
// values up front so a malformed UPI can never be persisted.
func NewUPI(scheme UPIScheme, value string, level UPILevel) (UPI, error) {
	if !knownSchemes[scheme] {
		return UPI{}, fmt.Errorf("dpp: unknown UPI scheme %q (EN 18219 permits GS1_DIGITAL_LINK, EN_IEC_61406, DID_V1, RFID_2D, DOI)", scheme)
	}
	if strings.TrimSpace(value) == "" {
		return UPI{}, fmt.Errorf("dpp: UPI value must not be empty")
	}
	if level == "" {
		level = LevelItem
	}
	return UPI{Scheme: scheme, Value: strings.TrimSpace(value), Level: level}, nil
}

// ParseUPI best-effort infers the scheme from a raw identifier string. It is
// conservative: it only claims a scheme when the string carries an unambiguous
// marker (URI scheme, GS1 AI token, DID/DOI prefix). Strings with no marker
// return an error rather than a guessed scheme — guessing a UPI scheme would
// misrepresent the identifier's authority (anti-greenwashing posture).
func ParseUPI(raw string) (UPI, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return UPI{}, fmt.Errorf("dpp: cannot parse empty UPI")
	}
	switch {
	case strings.HasPrefix(raw, "did:"):
		return NewUPI(SchemeDIDv1, raw, LevelItem)
	case strings.HasPrefix(raw, "doi:") || strings.HasPrefix(raw, "https://doi.org/"):
		return NewUPI(SchemeDOI, raw, LevelItem)
	case strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "http://"):
		// Web-based identifier. Only claim GS1 Digital Link when a GS1
		// Application Identifier is present (strict conformance). A plain web
		// link without a GS1 AI is a self-hosted resolver link, not a GS1 DL;
		// callers must construct it explicitly via NewUPI and report
		// conformance honestly via IsStrictGS1DigitalLink.
		if hasGS1ApplicationIdentifier(raw) {
			return NewUPI(SchemeGS1DigitalLink, raw, LevelItem)
		}
		return UPI{}, fmt.Errorf("dpp: web identifier %q has no GS1 Application Identifier; construct via NewUPI(SchemeGS1DigitalLink, ...) if it is a self-hosted resolver link", raw)
	}
	return UPI{}, fmt.Errorf("dpp: cannot infer UPI scheme for %q (provide scheme explicitly)", raw)
}

// hasGS1ApplicationIdentifier reports whether s carries a GS1 AI token.
func hasGS1ApplicationIdentifier(s string) bool {
	return gs1AIPath.MatchString(s) || gs1AIQuery.MatchString(s)
}

// IsStrictGS1DigitalLink reports whether the value is a conformant GS1 Digital
// Link (carries a GS1 Application Identifier). A self-hosted resolver link is
// resolver-ready but NOT a strict GS1 DL — callers must not claim GS1
// conformance for it. This honesty guards the anti-greenwashing posture.
func (u UPI) IsStrictGS1DigitalLink() bool {
	return u.Scheme == SchemeGS1DigitalLink && hasGS1ApplicationIdentifier(u.Value)
}

// segment returns the last path segment of a web UPI value, used to build
// audience-specific endpoints. For non-URL values it returns the value itself.
func (u UPI) segment() string {
	v := u.Value
	if i := strings.LastIndex(v, "/"); i >= 0 && i < len(v)-1 {
		return v[i+1:]
	}
	return v
}

// Resolve returns the link a given audience should follow for this UPI. For a
// strict GS1 Digital Link the resolver owns audience routing, so the UPI URI
// itself is returned for both audiences. For a self-hosted resolver link, the
// consumer lands on the 履历 page (the UPI value) and the regulator on the DPP
// data endpoint (future). This is the concrete "one code, many audiences".
func (u UPI) Resolve(audience Audience, resolverBase string) (string, error) {
	if u.IsStrictGS1DigitalLink() {
		return u.Value, nil
	}
	base := strings.TrimRight(resolverBase, "/")
	if base == "" {
		return "", fmt.Errorf("dpp: resolver base URL required to resolve UPI")
	}
	switch audience {
	case AudienceConsumer:
		return u.Value, nil // self-hosted consumer link is the UPI value itself
	case AudienceRegulator:
		return base + "/dpp/" + u.segment(), nil
	default:
		return "", fmt.Errorf("dpp: unknown audience %q", audience)
	}
}

// LinkEntry is one audience link inside a GS1 Digital Link resolver linkset.
type LinkEntry struct {
	Href     string `json:"href"`
	Rel      string `json:"rel"`      // gs1:defaultLink / gs1:pip / gs1:traceability / dpp:data
	Type     string `json:"type"`     // text/html, application/ld+json, ...
	Hreflang string `json:"hreflang,omitempty"`
}

// LinkSet is the GS1 Digital Link resolver "linkset" structure (ref.gs1.org
// resolver JSON schema). It is what a resolver returns for a UPI, and what 塑链
// emits today so the same QR is resolver-ready. The anchor is the UPI value;
// each item is one audience link.
type LinkSet struct {
	Anchor string       `json:"anchor"`
	Item   []LinkEntry  `json:"item"`
}

// Linkset builds the resolver linkset for this UPI given a resolver base. It is
// the machine-readable twin of Resolve(): the consumer link points at the 履历
// page, the regulator link at the DPP data endpoint.
func (u UPI) Linkset(resolverBase string) (LinkSet, error) {
	consumer, err := u.Resolve(AudienceConsumer, resolverBase)
	if err != nil {
		return LinkSet{}, err
	}
	regulator, err := u.Resolve(AudienceRegulator, resolverBase)
	if err != nil {
		return LinkSet{}, err
	}
	return LinkSet{
		Anchor: u.Value,
		Item: []LinkEntry{
			{Href: consumer, Rel: "gs1:defaultLink", Type: "text/html", Hreflang: "zh"},
			{Href: consumer, Rel: "gs1:pip", Type: "text/html", Hreflang: "zh"},
			{Href: regulator, Rel: "dpp:data", Type: "application/ld+json"},
		},
	}, nil
}

// LinksetJSON marshals the linkset to JSON (the resolver response body).
func (u UPI) LinksetJSON(resolverBase string) (string, error) {
	ls, err := u.Linkset(resolverBase)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(ls)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
