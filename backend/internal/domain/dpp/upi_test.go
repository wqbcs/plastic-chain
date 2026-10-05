package dpp

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewUPI_RejectsUnknownScheme(t *testing.T) {
	_, err := NewUPI(UPIScheme("BOGUS"), "value", LevelItem)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown UPI scheme")
}

func TestNewUPI_RejectsEmptyValue(t *testing.T) {
	_, err := NewUPI(SchemeGS1DigitalLink, "   ", LevelItem)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "must not be empty")
}

func TestNewUPI_TrimsAndDefaultsLevel(t *testing.T) {
	u, err := NewUPI(SchemeDIDv1, "  did:example:123  ", "")
	require.NoError(t, err)
	assert.Equal(t, "did:example:123", u.Value)
	assert.Equal(t, LevelItem, u.Level)
}

func TestNewUPI_AllFiveSchemesAccepted(t *testing.T) {
	schemes := []UPIScheme{SchemeGS1DigitalLink, SchemeENIEC61406, SchemeDIDv1, SchemeRFID2D, SchemeDOI}
	for _, s := range schemes {
		_, err := NewUPI(s, "x", LevelBatch)
		require.NoError(t, err, "scheme %s should be accepted", s)
	}
}

func TestParseUPI_DID(t *testing.T) {
	u, err := ParseUPI("did:example:abc")
	require.NoError(t, err)
	assert.Equal(t, SchemeDIDv1, u.Scheme)
	assert.Equal(t, "did:example:abc", u.Value)
}

func TestParseUPI_DOI(t *testing.T) {
	u, err := ParseUPI("https://doi.org/10.1234/xyz")
	require.NoError(t, err)
	assert.Equal(t, SchemeDOI, u.Scheme)
}

func TestParseUPI_GS1Strict(t *testing.T) {
	u, err := ParseUPI("https://id.gs1.org/01/09521234543213")
	require.NoError(t, err)
	assert.Equal(t, SchemeGS1DigitalLink, u.Scheme)
	assert.True(t, u.IsStrictGS1DigitalLink(), "URI with GS1 AI /01/ must be strict GS1 DL")
}

func TestParseUPI_GS1StrictViaQuery(t *testing.T) {
	u, err := ParseUPI("https://example.com/resolve?01=09521234543213")
	require.NoError(t, err)
	assert.True(t, u.IsStrictGS1DigitalLink())
}

func TestParseUPI_NonGS1WebReturnsError(t *testing.T) {
	// A plain web link without a GS1 AI is a self-hosted resolver link, NOT a
	// GS1 DL. ParseUPI must NOT guess; it returns an error so the caller
	// constructs it explicitly via NewUPI.
	_, err := ParseUPI("https://trace.example.com/trace/123")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no GS1 Application Identifier")
}

func TestParseUPI_EmptyReturnsError(t *testing.T) {
	_, err := ParseUPI("")
	require.Error(t, err)
}

func TestIsStrictGS1DigitalLink_SelfHostedFalse(t *testing.T) {
	u, err := NewUPI(SchemeGS1DigitalLink, "https://trace.example.com/trace/123", LevelItem)
	require.NoError(t, err)
	assert.False(t, u.IsStrictGS1DigitalLink(), "self-hosted link without GS1 AI is not strict GS1 DL")
}

func TestResolve_ConsumerSelfHostedReturnsValue(t *testing.T) {
	u, err := NewUPI(SchemeGS1DigitalLink, "https://trace.example.com/trace/123", LevelItem)
	require.NoError(t, err)
	link, err := u.Resolve(AudienceConsumer, "https://trace.example.com")
	require.NoError(t, err)
	assert.Equal(t, "https://trace.example.com/trace/123", link)
}

func TestResolve_RegulatorSelfHostedBuildsDPPPath(t *testing.T) {
	u, err := NewUPI(SchemeGS1DigitalLink, "https://trace.example.com/trace/123", LevelItem)
	require.NoError(t, err)
	link, err := u.Resolve(AudienceRegulator, "https://trace.example.com")
	require.NoError(t, err)
	assert.Equal(t, "https://trace.example.com/dpp/123", link)
}

func TestResolve_StrictGS1ReturnsURI(t *testing.T) {
	u, err := NewUPI(SchemeGS1DigitalLink, "https://id.gs1.org/01/09521234543213", LevelItem)
	require.NoError(t, err)
	require.True(t, u.IsStrictGS1DigitalLink())
	for _, aud := range []Audience{AudienceConsumer, AudienceRegulator} {
		link, err := u.Resolve(aud, "https://example.com")
		require.NoError(t, err)
		assert.Equal(t, "https://id.gs1.org/01/09521234543213", link)
	}
}

func TestResolve_UnknownAudienceErrors(t *testing.T) {
	u, err := NewUPI(SchemeDIDv1, "did:example:1", LevelItem)
	require.NoError(t, err)
	_, err = u.Resolve(Audience("OTHER"), "https://x.com")
	require.Error(t, err)
}

func TestResolve_EmptyBaseErrors(t *testing.T) {
	u, err := NewUPI(SchemeGS1DigitalLink, "https://trace.example.com/trace/123", LevelItem)
	require.NoError(t, err)
	_, err = u.Resolve(AudienceRegulator, "")
	require.Error(t, err)
}

func TestLinkset_ContainsConsumerAndRegulator(t *testing.T) {
	u, err := NewUPI(SchemeGS1DigitalLink, "https://trace.example.com/trace/123", LevelItem)
	require.NoError(t, err)
	ls, err := u.Linkset("https://trace.example.com")
	require.NoError(t, err)
	assert.Equal(t, "https://trace.example.com/trace/123", ls.Anchor)

	var rels []string
	for _, it := range ls.Item {
		rels = append(rels, it.Rel)
		assert.NotEmpty(t, it.Href)
	}
	assert.Contains(t, rels, "gs1:defaultLink")
	assert.Contains(t, rels, "dpp:data")

	// The regulator link must point at the DPP endpoint, not the 履历 page.
	var dppLink string
	for _, it := range ls.Item {
		if it.Rel == "dpp:data" {
			dppLink = it.Href
		}
	}
	assert.Equal(t, "https://trace.example.com/dpp/123", dppLink)
}

func TestLinksetJSON_ValidJSON(t *testing.T) {
	u, err := NewUPI(SchemeGS1DigitalLink, "https://trace.example.com/trace/123", LevelItem)
	require.NoError(t, err)
	js, err := u.LinksetJSON("https://trace.example.com")
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(js, "{\"anchor\""))
}
