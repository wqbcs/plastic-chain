// Package gs1 benchmarks the GS1 Digital Link URI parser.
package gs1

import (
	"testing"
)

// BenchmarkParseGS1DigitalLink measures parser latency with a full URI.
func BenchmarkParseGS1DigitalLink(b *testing.B) {
	uri := "https://id.example.eu/01/09506000134352/10/BATCH-001/21/SN001"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = ParseGS1DigitalLink(uri)
	}
}

// BenchmarkParseGS1ShortURI measures parser latency with a minimal URI.
func BenchmarkParseGS1ShortURI(b *testing.B) {
	uri := "https://id.example.eu/01/09506000134352"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = ParseGS1DigitalLink(uri)
	}
}

// BenchmarkParseInvalidURI measures error-path latency.
func BenchmarkParseInvalidURI(b *testing.B) {
	uri := "not-a-valid-uri"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = ParseGS1DigitalLink(uri)
	}
}

// BenchmarkBuildGS1DigitalLink measures builder latency.
func BenchmarkBuildGS1DigitalLink(b *testing.B) {
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = BuildGS1DigitalLink("https://id.example.eu", []Component{
			{AI: AITagGTIN, Value: "09506000134352"},
			{AI: AITagBatch, Value: "BATCH-001"},
			{AI: AITagSerial, Value: "SN001"},
		})
	}
}

// BenchmarkBuildBatchDPPURI measures URI construction for batch DPPs.
func BenchmarkBuildBatchDPPURI(b *testing.B) {
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = BuildBatchDPPURI("https://id.example.eu", "09506000134352", "BATCH-001")
	}
}

// BenchmarkBuildItemDPPURI measures URI construction for item DPPs.
func BenchmarkBuildItemDPPURI(b *testing.B) {
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = BuildItemDPPURI("https://id.example.eu", "09506000134352", "SN001")
	}
}
