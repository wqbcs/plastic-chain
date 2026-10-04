// Package share provides pure, framework-agnostic helpers for building
// consumer-facing share artifacts — the traceability poster growth flywheel
// (PRD §4.2 / §5.1.4). The server owns the verifiable QR; the client
// (mini-program canvas, e.g. Painter / wxml-to-canvas) owns the visual
// composition. This is the platform-optimal split: each end stays on its
// best-in-class stack, and the business kernel never depends on a rendering lib.
package share

import (
	"encoding/base64"

	"github.com/skip2/go-qrcode"
)

// TraceQRDataURL encodes traceURL into a PNG QR code and returns it as a
// base64 data URL (data:image/png;base64,...), ready to composite onto a
// poster canvas. size is the pixel dimension; callers pass 0 to accept the
// default (512). The function is a pure transform so it is trivially testable
// and free of any I/O or framework dependency.
func TraceQRDataURL(traceURL string, size int) (string, error) {
	if size <= 0 {
		size = 512
	}
	png, err := qrcode.Encode(traceURL, qrcode.Medium, size)
	if err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png), nil
}
