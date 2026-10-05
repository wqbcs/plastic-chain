package engagement

import "fmt"

// Instant feedback at the moment of the recycling action (F2 / P1-4).
//
// ACM DECS'25 + the recycling-app engagement literature are unanimous that the
// single biggest churn cause is *delayed* feedback: when a user's behavior has
// no visible consequence in the ~1.2s after the action, the motivational loop
// breaks (CRED/Scratch-card "instant reward closes the behavioral loop;
// deferred reward holds the relationship open"). 塑链's deposit action used to
// fire zero positive signal — all reward fired only at verify-time. This package
// computes the *optimistic* ack the C-end shows immediately after a deposit,
// and the exact delta that must be disclosed when the verified amount lands.
//
// It is a PURE function package: no DB, no clock, no side effects, so it is
// trivially unit-testable and mutation-testable (the negative cases target the
// guard branches, not the happy path, per the project's test-integrity rule.
//
// FeedbackStatus is the moment the user is in. It drives the UI copy + which
// number to lead with.
type FeedbackStatus string

const (
	// StatusPending: order has been submitted but not yet verified by the M-end
	// operator. The user is shown the optimistic estimate.
	StatusPending FeedbackStatus = "PENDING_VERIFY"
	// StatusVerified: verification complete. The optimistic estimate is
	// calibrated to the actual credit; any delta is disclosed (anti-
	// greenwashing: never let "promised 10, delivered 5" without saying so).
	StatusVerified FeedbackStatus = "VERIFIED"
)

// InstantFeedbackInput is everything needed to build the ack. All values are
// pre-computed by the caller (recycling service); this function does not query
// or call time.Now(), so it stays deterministic.
type InstantFeedbackInput struct {
	// OrderID is the freshly-created recycling order.
	OrderID uint64 `json:"order_id"`
	// Status is the current order status (pending vs verified).
	Status FeedbackStatus `json:"status"`
	// EstimatePoints is the optimistic points estimate the user sees at the
	// moment of deposit. Must be the same formula VerifyOrder will use to
	// credit (calcInfluencePoints + fallback) so the estimate is not a lie.
	EstimatePoints int `json:"estimate_points"`
	// VerifiedPoints is the actual credited amount. Non-zero only when
	// Status == StatusVerified.
	VerifiedPoints int `json:"verified_points,omitempty"`
	// CarbonReductionKg is the kgCO2e the deposit reduced, derived from the
	// user's own order (never invented).
	CarbonReductionKg float64 `json:"carbon_reduction_kg"`
	// CycleCount is the user's cumulative recycle count, for the "you're on
	// your Nth recycle" flywheel line.
	CycleCount int `json:"cycle_count"`
	// MessageKey is the i18n key the C-end renders. Pure — no copy here.
	MessageKey string `json:"message_key"`
}

// InstantFeedback is the payload pushed to the C-end immediately after the
// recycling action, via /ws/notify (realtimeHub.PublishToUser) or as the
// `instant_feedback` block of the SubmitOrder / VerifyOrder responses.
//
// The field names are chosen to be JSON-stable so the mini-program can render
// without a version handshake.
type InstantFeedback struct {
	// Event is a fixed tag ("recycle_submitted" / "recycle_verified") the
	// C-end switches on to drive the animation (fireworks / points pop).
	// Mirrors the gamification_service game_event sub convention so a single
	// WS handler can dispatch on `type=game_event` + `sub`.
	Event string `json:"event"`
	// OrderID is the order the ack belongs to.
	OrderID uint64 `json:"order_id"`
	// Status is the order state the user is in (drives the "awaiting
	// verification" vs "verified" copy).
	Status FeedbackStatus `json:"status"`
	// EstimatePoints is the optimistic number shown at deposit. Always
	// present — it is the whole point of the <1.2s feedback: the user gets a
	// *number* at the moment of action, not a spinner.
	EstimatePoints int `json:"estimate_points"`
	// VerifiedPoints is the actual credited amount. Present only on
	// StatusVerified (omitempty), so a pending ack does not advertise a
	// confirmed number it hasn't earned yet.
	VerifiedPoints int `json:"verified_points,omitempty"`
	// PointsDelta is VerifiedPoints - EstimatePoints when verified. Positive
	// = user earned more than estimated (reward reveal), negative = less.
	// The anti-greenwashing guard: a negative delta is surfaced, never hidden,
	// so the "promised N, delivered N-delta" gap is explicit.
	PointsDelta int `json:"points_delta,omitempty"`
	// CarbonReductionKg is the verified, attributed carbon-reduction number
	// for this deposit. It is the flywheel's core: a real, attributable,
	// relatable number (not an invented "feeling good").
	CarbonReductionKg float64 `json:"carbon_reduction_kg"`
	// CycleCount is the user's cumulative recycle count (for the "this is
	// your Nth recycle" flywheel line).
	CycleCount int `json:"cycle_count"`
	// MessageKey is the i18n key the C-end renders the headline under.
	MessageKey string `json:"message_key"`
}

// NewInstantFeedback builds the ack for a deposit moment. It enforces the
// invariant that only a PENDING or VERIFIED order can produce an ack — a
// REJECTED/RETURNED order must not fire a positive signal (the C-end would
// lie to the user). The status → event mapping is closed: any other status
// returns an error so a caller cannot accidentally ack a dead order.
//
// No time.Now() inside: the caller passes pre-computed inputs so the function
// stays pure and unit-testable.
func NewInstantFeedback(in InstantFeedbackInput) (InstantFeedback, error) {
	switch in.Status {
	case StatusPending:
		if in.EstimatePoints < 0 {
			return InstantFeedback{}, fmt.Errorf("engagement: negative estimate points %d", in.EstimatePoints)
		}
		return InstantFeedback{
			Event:            "recycle_submitted",
			OrderID:          in.OrderID,
			Status:           StatusPending,
			EstimatePoints:   in.EstimatePoints,
			CarbonReductionKg: in.CarbonReductionKg,
			CycleCount:       in.CycleCount,
			MessageKey:       in.MessageKey,
		}, nil
	case StatusVerified:
		delta := in.VerifiedPoints - in.EstimatePoints
		return InstantFeedback{
			Event:            "recycle_verified",
			OrderID:          in.OrderID,
			Status:           StatusVerified,
			EstimatePoints:   in.EstimatePoints,
			VerifiedPoints:   in.VerifiedPoints,
			PointsDelta:      delta,
			CarbonReductionKg: in.CarbonReductionKg,
			CycleCount:       in.CycleCount,
			MessageKey:       in.MessageKey,
		}, nil
	default:
		return InstantFeedback{}, fmt.Errorf("engagement: status %q is not a positive-feedback state (use PENDING_VERIFY or VERIFIED)", in.Status)
	}
}

// InstantFeedbackFor is a convenience that builds the ack from the same inputs
// the recycling service already computes at the moment of the action. It
// exists so the service layer can call one function instead of assembling the
// struct by hand (less copy-paste = fewer mutation sites to keep in sync).
func InstantFeedbackFor(status FeedbackStatus, orderID uint64, estimate, verified int, carbonKg float64, cycles int, msgKey string) (InstantFeedback, error) {
	return NewInstantFeedback(InstantFeedbackInput{
		OrderID:           orderID,
		Status:            status,
		EstimatePoints:    estimate,
		VerifiedPoints:    verified,
		CarbonReductionKg: carbonKg,
		CycleCount:        cycles,
		MessageKey:        msgKey,
	})
}
