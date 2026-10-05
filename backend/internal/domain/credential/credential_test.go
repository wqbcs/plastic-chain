package credential

import (
	"testing"
	"time"

	"github.com/plastic-chain/backend/internal/domain/engagement"
)

func fixedAt() time.Time {
	return time.Date(2026, 10, 5, 8, 0, 0, 0, time.UTC)
}

func twoWitnesses() []Evidence {
	return []Evidence{
		{Kind: EvidenceAI, OK: true, Weight: 1.0, ObservedMaterial: "PET"},
		{Kind: EvidenceQR, OK: true, Weight: 1.0},
	}
}

// Two independent OK witnesses => VERIFIED and the requested XP is released.
func TestEvaluate_VerifiedOnTwoKinds(t *testing.T) {
	rep := EvidenceReport{
		OrderID:         1,
		UserID:          9,
		Action:          "recycle_deposit",
		At:              fixedAt(),
		ClaimedMaterial: "PET",
		Evidence:        twoWitnesses(),
		RequestedXP:     50,
	}
	res := Evaluate(rep, nil)
	if res.Decision != DecisionVerified {
		t.Fatalf("expected VERIFIED, got %s (%s)", res.Decision, res.Reason)
	}
	// No prior events: full requested XP should release (50 < daily cap 200).
	if res.ReleasedXP != 50 {
		t.Fatalf("expected 50 XP released, got %d", res.ReleasedXP)
	}
	if !IsVerified(res) {
		t.Fatalf("IsVerified should be true for a verified decision with payout")
	}
}

// A single OK witness is a claim, not evidence: it must hold for review, and
// release nothing. This is the anti-trust-collapse core (one witness != proof).
func TestEvaluate_SingleWitnessIsPendingReview(t *testing.T) {
	rep := EvidenceReport{
		OrderID:       2,
		UserID:        9,
		Action:        "recycle_deposit",
		At:            fixedAt(),
		ClaimedMaterial: "PET",
		Evidence:      []Evidence{{Kind: EvidenceAI, OK: true, Weight: 1.0, ObservedMaterial: "PET"}},
		RequestedXP:   50,
	}
	res := Evaluate(rep, nil)
	if res.Decision != DecisionPendingReview {
		t.Fatalf("expected PENDING_REVIEW, got %s (%s)", res.Decision, res.Reason)
	}
	if res.ReleasedXP != 0 {
		t.Fatalf("pending review must release 0 XP, got %d", res.ReleasedXP)
	}
}

// An independent witness that observed a DIFFERENT material than claimed is a
// hard REJECT even when the corroborating weight is high. Killing this branch
// would let a lying claim pass, so the assertion is strict.
func TestEvaluate_ContradictionRejects(t *testing.T) {
	rep := EvidenceReport{
		OrderID:         3,
		UserID:          9,
		Action:          "recycle_deposit",
		At:              fixedAt(),
		ClaimedMaterial: "PET",
		Evidence: []Evidence{
			{Kind: EvidenceAI, OK: true, Weight: 1.0, ObservedMaterial: "METAL"},
			{Kind: EvidenceQR, OK: true, Weight: 1.0},
		},
		RequestedXP: 50,
	}
	res := Evaluate(rep, nil)
	if res.Decision != DecisionRejected {
		t.Fatalf("expected REJECTED on contradiction, got %s (%s)", res.Decision, res.Reason)
	}
	if res.ReleasedXP != 0 {
		t.Fatalf("rejected credential must release 0 XP, got %d", res.ReleasedXP)
	}
}

// Three copies of the SAME witness kind are still one witness: they must NOT
// auto-verify (the independence rule). Strict — a mutation that sums weights
// across duplicate kinds would falsely verify here.
func TestEvaluate_DuplicateKindsNotIndependent(t *testing.T) {
	rep := EvidenceReport{
		OrderID:       4,
		UserID:        9,
		Action:        "recycle_deposit",
		At:            fixedAt(),
		ClaimedMaterial: "PET",
		Evidence: []Evidence{
			{Kind: EvidenceAI, OK: true, Weight: 1.0, ObservedMaterial: "PET"},
			{Kind: EvidenceAI, OK: true, Weight: 1.0, ObservedMaterial: "PET"},
			{Kind: EvidenceAI, OK: true, Weight: 1.0, ObservedMaterial: "PET"},
		},
		RequestedXP: 50,
	}
	res := Evaluate(rep, nil)
	if res.Decision != DecisionPendingReview {
		t.Fatalf("three AI copies must stay PENDING_REVIEW (not independent), got %s", res.Decision)
	}
	if res.ReleasedXP != 0 {
		t.Fatalf("must release 0 XP, got %d", res.ReleasedXP)
	}
}

// A verified credential in the per-action cooldown still records as VERIFIED
// but releases 0 XP (anti-cheat gates the payout, not the fact).
func TestEvaluate_VerifiedButInCooldownPaysNothing(t *testing.T) {
	at := fixedAt()
	rep := EvidenceReport{
		OrderID:         5,
		UserID:          9,
		Action:          "recycle_deposit",
		At:              at,
		ClaimedMaterial: "PET",
		Evidence:        twoWitnesses(),
		RequestedXP:     50,
	}
	// A prior same-action event 30s ago is inside the default 2-min cooldown.
	prior := []engagement.XPEvent{{Action: "recycle_deposit", At: at.Add(-30 * time.Second), XP: 20}}
	res := Evaluate(rep, prior)
	if res.Decision != DecisionVerified {
		t.Fatalf("expected VERIFIED, got %s", res.Decision)
	}
	if res.ReleasedXP != 0 {
		t.Fatalf("cooldown must suppress the payout to 0, got %d", res.ReleasedXP)
	}
}

// A verified credential whose requested XP exceeds the daily cap is clamped to
// the remaining budget (F1 daily cap honored even on a verified credential).
func TestEvaluate_VerifiedClampedByDailyCap(t *testing.T) {
	at := fixedAt()
	rep := EvidenceReport{
		OrderID:         6,
		UserID:          9,
		Action:          "recycle_deposit",
		At:              at,
		ClaimedMaterial: "PET",
		Evidence:        twoWitnesses(),
		RequestedXP:     500, // way above the 200 daily cap
	}
	// No prior events today, so remaining = full 200 cap.
	res := Evaluate(rep, nil)
	if res.Decision != DecisionVerified {
		t.Fatalf("expected VERIFIED, got %s", res.Decision)
	}
	if res.ReleasedXP != 200 {
		t.Fatalf("expected clamp to daily cap 200, got %d", res.ReleasedXP)
	}
}

// No OK witness => REJECTED, never a silent pass.
func TestEvaluate_NoCorroborationRejects(t *testing.T) {
	rep := EvidenceReport{
		OrderID:       7,
		UserID:        9,
		Action:        "recycle_deposit",
		At:            fixedAt(),
		ClaimedMaterial: "PET",
		Evidence:      []Evidence{
			{Kind: EvidenceAI, OK: false, Weight: 1.0, Note: "material not detected"},
			{Kind: EvidenceQR, OK: false, Weight: 1.0},
		},
		RequestedXP: 50,
	}
	res := Evaluate(rep, nil)
	if res.Decision != DecisionRejected {
		t.Fatalf("expected REJECTED with no OK witness, got %s", res.Decision)
	}
	if res.ReleasedXP != 0 {
		t.Fatalf("must release 0 XP, got %d", res.ReleasedXP)
	}
}
