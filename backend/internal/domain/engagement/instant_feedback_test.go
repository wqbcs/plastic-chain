package engagement

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNewInstantFeedback_Pending verifies the deposit-moment ack: an optimistic
// estimate is surfaced (the whole point of <1.2s feedback), no verified number
// or delta is advertised yet, and the event tag drives the C-end animation.
func TestNewInstantFeedback_Pending(t *testing.T) {
	fb, err := NewInstantFeedback(InstantFeedbackInput{
		OrderID:           42,
		Status:            StatusPending,
		EstimatePoints:    30,
		CarbonReductionKg: 1.8,
		CycleCount:        5,
		MessageKey:        "feedback.recycle_submitted",
	})
	require.NoError(t, err)

	assert.Equal(t, "recycle_submitted", fb.Event)
	assert.Equal(t, uint64(42), fb.OrderID)
	assert.Equal(t, StatusPending, fb.Status)
	assert.Equal(t, 30, fb.EstimatePoints)
	// A pending ack must NOT advertise a verified number or a delta.
	assert.Zero(t, fb.VerifiedPoints)
	assert.Zero(t, fb.PointsDelta)
	assert.InDelta(t, 1.8, fb.CarbonReductionKg, 1e-9)
	assert.Equal(t, 5, fb.CycleCount)
}

// TestNewInstantFeedback_Verified verifies the calibration moment: the verified
// amount, the explicit delta (anti-greenwashing: the gap is disclosed, not
// hidden), and the "recycle_verified" event tag.
func TestNewInstantFeedback_Verified(t *testing.T) {
	// Verified > Estimate: positive delta (reward reveal).
	up, err := NewInstantFeedback(InstantFeedbackInput{
		OrderID:           7,
		Status:            StatusVerified,
		EstimatePoints:    30,
		VerifiedPoints:    45,
		CarbonReductionKg: 1.8,
		CycleCount:        5,
	})
	require.NoError(t, err)
	assert.Equal(t, "recycle_verified", up.Event)
	assert.Equal(t, 45, up.VerifiedPoints)
	assert.Equal(t, 15, up.PointsDelta)

	// Verified < Estimate: negative delta — surfaced, never swallowed.
	down, err := NewInstantFeedback(InstantFeedbackInput{
		OrderID:        7,
		Status:         StatusVerified,
		EstimatePoints: 30,
		VerifiedPoints: 20,
	})
	require.NoError(t, err)
	assert.Equal(t, -10, down.PointsDelta)
}

// TestNewInstantFeedback_RejectedStatusMustError is the anti-lie guard: a
// REJECTED / RETURNED / any non-positive status must not produce a positive
// ack. This is the mutation-kill target — if the switch loses its default
// branch or returns zero-InstantFeedback without error, this test goes red.
func TestNewInstantFeedback_RejectedStatusMustError(t *testing.T) {
	for _, bad := range []FeedbackStatus{"REJECTED", "RETURNED", "CANCELED", ""} {
		_, err := NewInstantFeedback(InstantFeedbackInput{
			OrderID:        1,
			Status:         bad,
			EstimatePoints: 10,
		})
		assert.Error(t, err, "status %q must be rejected", bad)
	}
}

// TestNewInstantFeedback_NegativeEstimateMustError is the other guard branch:
// even in a PENDING state, a negative estimate is nonsensical (the C-end would
// display a negative point pop) and must be refused.
func TestNewInstantFeedback_NegativeEstimateMustError(t *testing.T) {
	_, err := NewInstantFeedback(InstantFeedbackInput{
		OrderID:        1,
		Status:         StatusPending,
		EstimatePoints: -1,
	})
	assert.Error(t, err)
}

// TestInstantFeedbackFor_Convenience verifies the one-liner constructor
// produces the same payload as NewInstantFeedback with the fully-specified
// input (no drift between the two entry points).
func TestInstantFeedbackFor_Convenience(t *testing.T) {
	a, errA := InstantFeedbackFor(StatusPending, 9, 25, 0, 1.2, 3, "k")
	require.NoError(t, errA)
	b, errB := NewInstantFeedback(InstantFeedbackInput{
		OrderID: 9, Status: StatusPending, EstimatePoints: 25,
		CarbonReductionKg: 1.2, CycleCount: 3, MessageKey: "k",
	})
	require.NoError(t, errB)
	assert.Equal(t, b, a)
}
