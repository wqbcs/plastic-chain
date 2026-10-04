package share

import (
	"encoding/base64"
	"image/png"
	"strings"
	"testing"
)

// smallest returns the smaller of a and b without importing math for a test helper.
func smallest(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// TestTraceQRDataURLValidPNG asserts the output is a real, decodable PNG
// wrapped in a data URL — not a tautology or a no-op pass.
func TestTraceQRDataURLValidPNG(t *testing.T) {
	const url = "https://trace.sulian.app/trace/SL2026ABCD0001"
	dataURL, err := TraceQRDataURL(url, 512)
	if err != nil {
		t.Fatalf("TraceQRDataURL returned error: %v", err)
	}
	if !strings.HasPrefix(dataURL, "data:image/png;base64,") {
		t.Fatalf("expected data URL prefix, got %q", dataURL[:smallest(32, len(dataURL))])
	}
	b64 := strings.TrimPrefix(dataURL, "data:image/png;base64,")
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatalf("base64 decode failed: %v", err)
	}
	if _, err := png.Decode(strings.NewReader(string(raw))); err != nil {
		t.Fatalf("decoded bytes are not a valid PNG: %v", err)
	}
}

// TestTraceQRDataURLDeterministic guards against a non-deterministic encoder
// that would make cached posters unstable.
func TestTraceQRDataURLDeterministic(t *testing.T) {
	const url = "https://trace.sulian.app/trace/SL2026ABCD0001"
	a, err := TraceQRDataURL(url, 256)
	if err != nil {
		t.Fatalf("first call error: %v", err)
	}
	b, err := TraceQRDataURL(url, 256)
	if err != nil {
		t.Fatalf("second call error: %v", err)
	}
	if a != b {
		t.Fatalf("QR output is not deterministic for the same input")
	}
}

// TestTraceQRDataURLDifferentURLsDiffer confirms the encoder actually encodes
// content (a constant image for every input would be a silent bug).
func TestTraceQRDataURLDifferentURLsDiffer(t *testing.T) {
	a, _ := TraceQRDataURL("https://trace.sulian.app/trace/AAA", 256)
	b, _ := TraceQRDataURL("https://trace.sulian.app/trace/BBB", 256)
	if a == b {
		t.Fatalf("different trace URLs must produce different QR codes")
	}
}

// TestTraceQRDataURLDefaultSize confirms the zero-size fallback path works.
func TestTraceQRDataURLDefaultSize(t *testing.T) {
	out, err := TraceQRDataURL("https://trace.sulian.app/trace/ZZZ", 0)
	if err != nil {
		t.Fatalf("default-size call error: %v", err)
	}
	if !strings.HasPrefix(out, "data:image/png;base64,") {
		t.Fatalf("default size produced an invalid data URL")
	}
}
