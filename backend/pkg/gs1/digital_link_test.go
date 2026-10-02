package gs1

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseGS1DigitalLink_BasicBatch(t *testing.T) {
	uri := "https://id.example.eu/01/09506000134352/10/BATCH-001"
	r, err := ParseGS1DigitalLink(uri)
	require.NoError(t, err)
	require.Equal(t, "id.example.eu", r.Domain)
	require.True(t, r.HasGTIN())
	require.Equal(t, "09506000134352", r.FindComponent("01"))
	require.Equal(t, "BATCH-001", r.FindComponent("10"))
	require.Equal(t, "", r.FindComponent("21"))
}

func TestParseGS1DigitalLink_ItemSerial(t *testing.T) {
	uri := "https://id.example.eu/01/09506000134352/21/SN-ABC123"
	r, err := ParseGS1DigitalLink(uri)
	require.NoError(t, err)
	require.Equal(t, "09506000134352", r.FindComponent("01"))
	require.Equal(t, "SN-ABC123", r.FindComponent("21"))
}

func TestParseGS1DigitalLink_FullBatchWithExpiry(t *testing.T) {
	uri := "https://id.example.eu/01/09506000134352/10/LOT-2026-Q1/21/SN-0042/17/270218"
	r, err := ParseGS1DigitalLink(uri)
	require.NoError(t, err)
	require.Equal(t, "LOT-2026-Q1", r.FindComponent("10"))
	require.Equal(t, "SN-0042", r.FindComponent("21"))
	require.Equal(t, "270218", r.FindComponent("17"))
}

func TestParseGS1DigitalLink_WithQuery(t *testing.T) {
	uri := "https://id.example.eu/01/09506000134352/10/LOT-001?ver=1"
	r, err := ParseGS1DigitalLink(uri)
	require.NoError(t, err)
	require.Equal(t, "id.example.eu", r.Domain)
	require.Equal(t, "LOT-001", r.FindComponent("10"))
}

func TestParseGS1DigitalLink_Empty(t *testing.T) {
	_, err := ParseGS1DigitalLink("")
	require.Error(t, err)
}

func TestParseGS1DigitalLink_NoHTTPS(t *testing.T) {
	_, err := ParseGS1DigitalLink("http://id.example.eu/01/09506000134352")
	require.Error(t, err)
	require.Contains(t, err.Error(), "HTTPS")
}

func TestParseGS1DigitalLink_NoGTIN(t *testing.T) {
	_, err := ParseGS1DigitalLink("https://id.example.eu/10/LOT-001")
	require.Error(t, err)
}

func TestParseGS1DigitalLink_MissingDomain(t *testing.T) {
	_, err := ParseGS1DigitalLink("/01/09506000134352")
	require.Error(t, err)
}

func TestBuildGS1DigitalLink_Basic(t *testing.T) {
	uri, err := BuildGS1DigitalLink("id.example.eu", []Component{
		{AI: "01", Value: "09506000134352"},
		{AI: "10", Value: "LOT-001"},
	})
	require.NoError(t, err)
	require.Equal(t, "https://id.example.eu/01/09506000134352/10/LOT-001", uri)
}

func TestBuildGS1DigitalLink_NoGTIN(t *testing.T) {
	_, err := BuildGS1DigitalLink("id.example.eu", []Component{
		{AI: "10", Value: "LOT-001"},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "first component must be GTIN")
}

func TestBuildGS1DigitalLink_EmptyDomain(t *testing.T) {
	_, err := BuildGS1DigitalLink("", nil)
	require.Error(t, err)
}

func TestBuildBatchDPPURI_DefaultDomain(t *testing.T) {
	uri := BuildBatchDPPURI("", "09506000134352", "BATCH-001")
	require.Equal(t, "https://id.test.dpp.example.eu/01/09506000134352/10/BATCH-001", uri)
}

func TestBuildBatchDPPURI_CustomDomain(t *testing.T) {
	uri := BuildBatchDPPURI("id.example.eu", "09506000134352", "BATCH-001")
	require.Equal(t, "https://id.example.eu/01/09506000134352/10/BATCH-001", uri)
}

func TestBuildBatchDPPURI_EmptyParams(t *testing.T) {
	uri := BuildBatchDPPURI("", "", "")
	require.Equal(t, "https://id.test.dpp.example.eu/01/00000000000000/10/BATCH-000", uri)
}

func TestBuildItemDPPURI(t *testing.T) {
	uri := BuildItemDPPURI("id.example.eu", "09506000134352", "SN-ABC123")
	require.Equal(t, "https://id.example.eu/01/09506000134352/21/SN-ABC123", uri)
}

func TestBuildItemDPPURI_EmptyParams(t *testing.T) {
	uri := BuildItemDPPURI("", "", "")
	require.Equal(t, "https://id.test.dpp.example.eu/01/00000000000000/21/SN-000", uri)
}

func TestParseGS1DigitalLink_EdgeCases(t *testing.T) {
	// Trailing slash should not crash.
	r, err := ParseGS1DigitalLink("https://id.example.eu/01/09506000134352/10/BATCH-001/")
	require.NoError(t, err)
	require.Equal(t, "BATCH-001", r.FindComponent("10"))

	// Multiple empty segments.
	r2, err := ParseGS1DigitalLink("https://id.example.eu/01/09506000134352//10//BATCH-001")
	require.NoError(t, err)
	require.Equal(t, "09506000134352", r2.FindComponent("01"))
}

func TestParseDomainFromRequest(t *testing.T) {
	// Configured domain wins.
	require.Equal(t, "id.example.eu", ParseDomainFromRequest("host.example.com", "id.example.eu"))
	// Fallback to request host.
	require.Equal(t, "host.example.com", ParseDomainFromRequest("host.example.com", ""))
	// Final fallback.
	require.Equal(t, "id.test.dpp.example.eu", ParseDomainFromRequest("", ""))
}
