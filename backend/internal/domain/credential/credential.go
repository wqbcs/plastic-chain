// Package credential models the Proof-of-Action decision for 塑链's 履历 —
// the trust foundation of the "可信任" value lever (PRD §价值反转乘数项).
//
// Every reference in the open-source survey (BinGo AI proof-verification,
// TrashToken YOLO "both a person AND a bin present", trash2tree before/after
// diff) lands on the same shape: gate rewards on a CREDENTIAL EVENT that
// proves the action really happened. That is exactly what 塑链 already has a
// piece of — the fail-closed AI client (client.Recognition with
// ErrNoProvenance / ErrNotRealInference) — so this package does NOT re-do the
// inference. It is the pure, framework-free DECISION LAYER on top: given a set
// of independent evidence signals, it decides VERIFIED / PENDING_REVIEW /
// REJECTED and, only for VERIFIED, releases a points grant that is still
// bound by F1's anti-cheat (daily cap + per-action cooldown).
//
// Evidence is kept deliberately framework-agnostic and JSON-stable so any
// source (AI, M-end operator, scan QR) can feed it in, and so the decision
// can be unit-tested and mutation-tested without a DB, clock, or a live model.
package credential

import (
	"time"

	"github.com/plastic-chain/backend/internal/domain/engagement"
)

// Decision is the outcome of a proof-of-action credential evaluation.
type Decision string

const (
	// DecisionVerified: enough independent evidence that the action is real.
	// Points may be released (still subject to anti-cheat).
	DecisionVerified Decision = "VERIFIED"
	// DecisionPendingReview: evidence is incomplete or borderline. The action is
	// recorded as a credential event (it belongs in the 履历 timeline) but no
	// points are released until a human confirms. Never a silent pass.
	DecisionPendingReview Decision = "PENDING_REVIEW"
	// DecisionRejected: the evidence contradicts the claim (e.g. the AI says
	// the material is not what was declared, or the image is tampered). No
	// points; the event is recorded as a flagged credential.
	DecisionRejected Decision = "REJECTED"
)

// EvidenceKind is the source channel of a single piece of evidence. Distinct
// kinds must be INDEPENDENT for the quorum to mean anything (a single AI read
// repeated three times is still one witness).
type EvidenceKind string

const (
	// EvidenceAI is a real inference from the fail-closed AI client (provenance
	// engine must be a real model — that invariant lives in the client, not here).
	EvidenceAI EvidenceKind = "AI"
	// EvidenceOperator is an M-end operator's scan/confirmation at the point.
	EvidenceOperator EvidenceKind = "OPERATOR"
	// EvidenceQR is a UPI / QR scan tying the item to a verified product 履历.
	EvidenceQR EvidenceKind = "QR"
)

	// Evidence is one independent observation about a recycling action.
type Evidence struct {
	// Kind is the source channel (must be one of the EvidenceKind constants).
	Kind EvidenceKind `json:"kind"`
	// OK is whether this witness corroborates the claimed action.
	OK bool `json:"ok"`
	// Weight is the strength of this witness (>=0). A QR scan is usually
	// weighted higher than a bare AI read because it ties to a verified 履历.
	Weight float64 `json:"weight"`
	// ObservedMaterial is what this witness actually saw (empty when the
	// witness kind does not observe material, e.g. a bare QR). When non-empty
	// and it contradicts the report's ClaimedMaterial, the credential is a
	// hard REJECT — the anti-lie guard: proving the WRONG material is worse
	// than proving nothing.
	ObservedMaterial string `json:"observed_material,omitempty"`
	// Note is a short human-readable reason (anti-greenwashing disclosure:
	// a PENDING_REVIEW / REJECTED decision always carries WHY, never a mystery).
	Note string `json:"note,omitempty"`
}

// EvidenceReport is the full proof-of-action dossier for one recycling order.
type EvidenceReport struct {
	// OrderID is the recycling order this credential belongs to.
	OrderID uint64 `json:"order_id"`
	// UserID is the acting user.
	UserID uint64 `json:"user_id"`
	// Action is the credential event tag (e.g. "recycle_deposit").
	Action string `json:"action"`
	// At is when the action happened (anti-cheat cooldown basis). Pure — the
	// caller passes a real timestamp; this package never calls time.Now().
	At time.Time `json:"at"`
	// ClaimedMaterial is what the user declared; a contradicting AI read is a
	// REJECT signal (you cannot claim PET and have the model see metal).
	ClaimedMaterial string `json:"claimed_material,omitempty"`
	// Evidence is the set of independent witnesses. Order-independent.
	Evidence []Evidence `json:"evidence"`
	// RequestedXP is the points the caller wants to release on a VERIFIED
	// decision. It is ALWAYS further bounded by F1 anti-cheat in Evaluate.
	RequestedXP int `json:"requested_xp"`
}

// EvalResult is the outcome of Evaluate. It is JSON-stable so it can be
// persisted as the credential event that lands on the 履历 timeline.
type EvalResult struct {
	Decision    Decision `json:"decision"`
	// ReleasedXP is the points actually released. Zero whenever the decision is
	// not VERIFIED — anti-greenwashing: a pending/rejected event never pays out.
	ReleasedXP int `json:"released_xp"`
	// Reason is a stable, human-readable one-liner (the "why").
	Reason string `json:"reason"`
}

// quorum is the minimum independent evidence weight required for a VERIFIED
// decision on its own. Below it, an order can only reach PENDING_REVIEW.
//
// It is intentionally a small, named constant (not a magic number in the
// caller): a single AI read alone (Weight 1.0) does NOT auto-verify. Two
// corroborating independent signals (AI+QR, or AI+operator) do. This is the
// direct counter to the "trust collapse" pain point — one witness is a claim,
// two independent witnesses are evidence.
const quorum = 2.0

// evaluatePolicy is the pure ruleset that turns a report into a decision.
// Splitting it out (rather than inlining into Evaluate) makes each branch
// independently testable and lets a config-driven variant (D2: 防刷分规则配置化)
// later override the constants without touching the decision logic.
type evaluatePolicy struct {
	quorum      float64
	minXPCap    int
}

// defaultPolicy is the safe, evidence-led defaults.
func defaultPolicy() evaluatePolicy {
	return evaluatePolicy{quorum: quorum, minXPCap: 0}
}

// Evaluate decides a credential. It is a pure function: no DB, no clock, no
// side effects. The ONLY inputs are the report and the prior anti-cheat event
// history (so the released XP respects F1's daily cap + cooldown).
//
// Decision logic, in priority order:
//  1. Contradiction first: any witness whose Kind corroborates a DIFFERENT
//     material than ClaimedMaterial rejects the credential (the anti-lie
//     guard — a credential that proves the wrong thing is worse than none).
//  2. Corroborating weight: sum the Weight of OK witnesses of DISTINCT kinds.
//     Reaching the quorum with at least two independent kinds => VERIFIED.
//  3. Sub-quorum but at least one OK witness => PENDING_REVIEW.
//  4. No OK witness => REJECTED.
//
// On VERIFIED the requested XP is then bound by F1 anti-cheat (daily cap +
// cooldown) so a verified-but-boosted submission cannot farm beyond the rules.
func Evaluate(report EvidenceReport, events []engagement.XPEvent) EvalResult {
	p := defaultPolicy()

	// 1) Contradiction: a real, independent witness that OBSERVED a different
	// material than claimed is a hard reject. (The client already guarantees
	// AI provenance; here we only guard the semantic claim-vs-observation gap.)
	for _, e := range report.Evidence {
		if e.OK && e.ObservedMaterial != "" && report.ClaimedMaterial != "" && e.ObservedMaterial != report.ClaimedMaterial {
			return EvalResult{
				Decision: DecisionRejected,
				Reason:   "independent observation contradicts the claimed material (" + e.ObservedMaterial + " vs " + report.ClaimedMaterial + ")",
			}
		}
	}

	// 2) Independent corroborating weight.
	var okWeight float64
	seenKinds := map[EvidenceKind]bool{}
	for _, e := range report.Evidence {
		if !e.OK {
			continue
		}
		// Only the first OK witness of each kind counts toward independence; a
		// third AI read adds no new witness. This is what makes "quorum of two
		// kinds" mean anything instead of "three copies of one witness".
		if seenKinds[e.Kind] {
			continue
		}
		seenKinds[e.Kind] = true
		okWeight += e.Weight
	}
	kindCount := len(seenKinds)

	switch {
	case okWeight >= p.quorum && kindCount >= 2:
		// VERIFIED: release the requested XP, bounded by F1 anti-cheat.
		capCfg := engagement.DefaultAntiCheatConfig()
		grant, _ := engagement.EvaluateXPCap(report.RequestedXP, events, report.At, capCfg)
		if engagement.WithinCooldown(report.Action, events, report.At, capCfg) {
			// The action itself is still real (verified) but the reward is in
			// cooldown: record it, release nothing. Anti-cheat gates the
			// PAYOUT, not the fact. (Consistent with F2's "cooldown gates the
			// reward, never the optimistic ack".)
			return EvalResult{
				Decision:   DecisionVerified,
				ReleasedXP: 0,
				Reason:     "verified but reward in per-action cooldown; credential recorded, no payout",
			}
		}
		return EvalResult{
			Decision:   DecisionVerified,
			ReleasedXP: grant,
			Reason:     "corroborated by " + itoa(kindCount) + " independent witness kinds (weight " + ftoa(okWeight) + ")",
		}
	case okWeight > 0:
		return EvalResult{
			Decision: DecisionPendingReview,
			Reason:   "single-witness credential; held for review (weight " + ftoa(okWeight) + ")",
		}
	default:
		return EvalResult{
			Decision: DecisionRejected,
			Reason:   "no corroborating evidence",
		}
	}
}

// IsVerified is a convenience predicate for callers that only care whether a
// credential released any points.
func IsVerified(r EvalResult) bool { return r.Decision == DecisionVerified && r.ReleasedXP > 0 }
