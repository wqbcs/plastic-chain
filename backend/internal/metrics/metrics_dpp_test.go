package metrics

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/require"
)

// counterValue reads a prometheus.Counter's current value without pulling in
// the extra testutil dependency (which would require a new go.sum entry).
func counterValue(c prometheus.Counter) float64 {
	var m dto.Metric
	_ = c.Write(&m)
	return m.GetCounter().GetValue()
}

// TestDPPScanCounter verifies the consumer scan counter increments exactly once
// per call (powers abuse detection + commercialization data loop).
func TestDPPScanCounter(t *testing.T) {
	before := counterValue(dppScanTotal)
	RecordDPPScan()
	RecordDPPScan()
	require.Equal(t, before+2, counterValue(dppScanTotal))
}

// TestDPPVerifyStateCounter verifies per-state verification outcomes are
// recorded with the correct (state, result) labels.
func TestDPPVerifyStateCounter(t *testing.T) {
	RecordDPPVerifyState("seal", "valid")
	RecordDPPVerifyState("seal", "valid")
	RecordDPPVerifyState("seal", "invalid")
	RecordDPPVerifyState("eidas", "valid")
	RecordDPPVerifyState("content", "invalid")

	require.Equal(t, float64(2), counterValue(dppVerifyStateTotal.WithLabelValues("seal", "valid")))
	require.Equal(t, float64(1), counterValue(dppVerifyStateTotal.WithLabelValues("seal", "invalid")))
	require.Equal(t, float64(1), counterValue(dppVerifyStateTotal.WithLabelValues("eidas", "valid")))
	require.Equal(t, float64(1), counterValue(dppVerifyStateTotal.WithLabelValues("content", "invalid")))
}

// TestBoolToResult keeps the label mapping stable and obvious.
func TestBoolToResult(t *testing.T) {
	require.Equal(t, "valid", BoolToResult(true))
	require.Equal(t, "invalid", BoolToResult(false))
}

// TestDPPNotFoundCounter verifies the not-found counter increments on each call.
func TestDPPNotFoundCounter(t *testing.T) {
	before := counterValue(dppNotFoundTotal)
	RecordDPPNotFound()
	RecordDPPNotFound()
	require.Equal(t, before+2, counterValue(dppNotFoundTotal))
}
