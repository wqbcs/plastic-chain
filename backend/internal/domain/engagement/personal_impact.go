// Personal impact panel decision layer (F5 / P1-5).
//
// The C-end's per-product 履历 page already carries a verifiable impact block
// (plan P1-1 SourceSummary): cycle count + verifiable carbon reduction +
// relatable, auditable equivalences. F5 is the USER-level twin: a shareable
// personal impact picture that turns the user's own carbon account + verified
// recycling facts into the same kind of relatable, anti-greenwashing impact
// statement.
//
// Open-source precedent (researched before building):
//   - GreenLife Carbon (个人碳账户) anchors "一棵树固碳折合 18.9 kg 减排" —
//     equivalence anchoring is the core relatable-impact pattern.
//   - EcoTracker / EcoTrack AI surface "CO₂ equivalences as trees / flights /
//     phone charges" and an "Eco Score (0-100)" ring — impact made concrete.
//   - Both keep the math fully transparent/auditable (factors + source cited).
//
// The single anti-greenwashing lever, reused from P1-1 / F6: every number is
// derived from the user's own real data (carbon account + the operator-cited
// equivalence reference table), NEVER invented for morale. The equivalence
// row's SourceName/SourceURL/Version are forwarded so the C-end can cite the
// source — transparency is the point.
//
// This is a PURE function library: no DB, no clock, no side effects. It takes
// the raw facts a service already has (the carbon account row, the user's
// verified recycling aggregates, the equivalence reference rows) and returns
// the JSON-stable shareable impact view. The service owns persistence; this
// layer owns the DECISION.
package engagement

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// UserEquivalenceRow is one row of the operator-cited carbon-equivalence
// reference table, as the service reads it out of CarbonRepository. The
// Factor is the per-unit equivalence (e.g. kg CO2e per tree, per km not
// driven, per kWh saved). It mirrors model.CarbonEquivalence without the
// service reaching into the model for the pure layer (decoupling: the pure
// decision layer depends only on this small value type).
type UserEquivalenceRow struct {
	Name       string  `json:"name"`
	Unit       string  `json:"unit"`
	Factor     float64 `json:"factor"`
	SourceName string  `json:"source_name"`
	SourceURL  string  `json:"source_url"`
	Version    string  `json:"version"`
}

// EquivalenceView is one relatable equivalence rendered on the panel.
// Amount = CarbonReductionKg / Factor, so "12.4 kg CO2e reduced ≈ 0.66 trees
// planted (factor 18.9)". SourceName/URL/Version are forwarded verbatim for
// the C-end citation — the anti-greenwashing lever.
type EquivalenceView struct {
	Name       string  `json:"name"`
	Unit       string  `json:"unit"`
	Amount     float64 `json:"amount"`
	SourceName string  `json:"source_name"`
	SourceURL  string  `json:"source_url"`
	Version    string  `json:"version"`
}

// PersonalImpactInput is everything a service has already aggregated for the
// user's own carbon account + recycling, handed to the pure decision layer.
// All values are pre-computed; the pure layer does no time.Now() / DB call so
// it stays deterministic and mutation-testable.
type PersonalImpactInput struct {
	// UserCarbonReductionKg is the user's cumulative verified carbon reduction
	// (CarbonAccount.TotalCarbonReductionKg). The panel's core number.
	UserCarbonReductionKg float64
	// TotalRecycledKg is the user's cumulative recycled plastic weight
	// (CarbonAccount.TotalRecycledKg).
	TotalRecycledKg float64
	// CyclesCompleted is the user's verified recycle count
	// (CarbonAccount.CyclesCompleted) — the flywheel line.
	CyclesCompleted int
	// BadgeLevel is the user's current badge tier (BRONZE/SILVER/GOLD/...).
	BadgeLevel string
	// Equivalences is the operator-cited reference table to anchor against.
	// Rows with Factor <= 0 are dropped (a zero/negative factor would divide by
	// zero or produce a nonsensical amount — the fail-closed guard).
	Equivalences []UserEquivalenceRow
	// StreakDays is the user's current consecutive-day activity streak, read
	// by the service from the F1 streak primitive (0 when inactive). It is the
	// "keep the loop alive" flywheel number, surfaced without re-deriving it.
	StreakDays int
}

// PersonalImpactView is the JSON-stable shareable personal-impact panel. Field
// names are chosen to be stable so the mini-program can render without a
// version handshake (the PRD "履历可感知 / 可信任 / 可分享" value lever).
type PersonalImpactView struct {
	// CarbonReductionKg leads the panel: the one real, attributable number.
	CarbonReductionKg float64 `json:"carbon_reduction_kg"`
	// TotalRecycledKg is the physical weight of post-consumer plastic the user
	// has recycled (relatable: "you recycled N kg of plastic").
	TotalRecycledKg float64 `json:"total_recycled_kg"`
	// CyclesCompleted is the cumulative verified-recycle count.
	CyclesCompleted int `json:"cycles_completed"`
	// BadgeLevel is the user's current badge tier.
	BadgeLevel string `json:"badge_level"`
	// StreakDays is the current activity streak (flywheel "keep going" number).
	StreakDays int `json:"streak_days"`
	// Equivalences are the relatable, auditable anchors (sorted descending by
	// amount so the biggest/most-striking anchor renders first — the same
	// "lead with the most impressive but still verifiable" ordering used by
	// the product-level summary).
	Equivalences []EquivalenceView `json:"equivalences"`
	// ShareTagline is the single-line shareable impact sentence data, i18n-key
	// free (the C-end renders copy; this is just the structured numbers).
	ShareTagline ShareTagline `json:"share_tagline"`
}

// ShareTagline holds the structured inputs the C-end composes into the
// "share card" headline. Keeping it structured (not pre-rendered copy) means
// the mini-program stays in control of the actual wording / localization.
type ShareTagline struct {
	// HeadlineNumber is the lead number (carbon reduction kg, rounded to a
	// human-friendly 1 decimal).
	HeadlineNumber float64 `json:"headline_number"`
	// HeadlineUnit is the lead unit ("kgCO2e").
	HeadlineUnit string `json:"headline_unit"`
	// CycleCount is the cumulative recycle count for the "your Nth recycle"
	// line.
	CycleCount int `json:"cycle_count"`
	// TreesPlanted is the single most-relatable equivalence amount (the
	// "≈ N trees" line). 0 when no tree row exists.
	TreesPlanted float64 `json:"trees_planted,omitempty"`
	// MessageKey is the i18n key the C-end renders the card under. Pure —
	// no copy here (mirrors InstantFeedback.MessageKey).
	MessageKey string `json:"message_key"`
}

// treesSourceHints are the substrings (Chinese + English) an operator may name
// the tree-equivalence row with. A row whose name contains any hint becomes the
// relatable "≈ N trees" anchor for the share tagline. When no row matches,
// TreesPlanted stays 0 and the C-end omits the tree line — NOT a hard gate: an
// unmatched table still yields the full panel.
var treesSourceHints = []string{"tree", "树", "植树"}

// BuildPersonalImpact is the pure personal-impact decision. It enforces the
// anti-greenwashing invariants:
//   - A negative carbon reduction is rejected (the C-end must never show a
//     "you reduced -X kg" lie).
//   - Equivalences with Factor <= 0 are dropped (division guard, fail-closed:
//     a broken factor never renders a bogus amount).
//   - Equivalences are sorted descending by amount and capped so a huge
//     reference table cannot bloat the panel (the top 8 relatable anchors).
//   - The share tagline's lead number is rounded to 1 decimal (human-friendly,
//     still honest — never a fabricated whole).
//
// The caller (service) is responsible for feeding real, verified data; this
// layer only shapes + guards.
func BuildPersonalImpact(in PersonalImpactInput) (PersonalImpactView, error) {
	if in.UserCarbonReductionKg < 0 {
		return PersonalImpactView{}, fmt.Errorf("engagement: personal impact cannot have negative carbon reduction %v", in.UserCarbonReductionKg)
	}

	view := PersonalImpactView{
		CarbonReductionKg: in.UserCarbonReductionKg,
		TotalRecycledKg:   in.TotalRecycledKg,
		CyclesCompleted:   in.CyclesCompleted,
		BadgeLevel:        in.BadgeLevel,
		StreakDays:        in.StreakDays,
	}

	const maxEquivalences = 8
	kept := make([]EquivalenceView, 0, len(in.Equivalences))
	for _, row := range in.Equivalences {
		// Division guard: a zero or negative factor produces an infinite or
		// nonsense amount. Drop it (fail-closed) rather than show a lie.
		if row.Factor <= 0 {
			continue
		}
		amount := in.UserCarbonReductionKg / row.Factor
		if math.IsInf(amount, 1) || math.IsNaN(amount) {
			continue
		}
		kept = append(kept, EquivalenceView{
			Name:       row.Name,
			Unit:       row.Unit,
			Amount:     amount,
			SourceName: row.SourceName,
			SourceURL:  row.SourceURL,
			Version:    row.Version,
		})
	}
	// Sort descending by amount (most striking anchor first), stable for ties.
	sort.SliceStable(kept, func(i, j int) bool {
		return kept[i].Amount > kept[j].Amount
	})
	if len(kept) > maxEquivalences {
		kept = kept[:maxEquivalences]
	}
	view.Equivalences = kept

	// Share tagline: lead with the rounded carbon number + the trees anchor
	// when a recognizable tree row exists.
	round1 := func(f float64) float64 {
		if f < 0 {
			f = -f
		}
		return math.Round(f*10) / 10
	}
	tagline := ShareTagline{
		HeadlineNumber: round1(in.UserCarbonReductionKg),
		HeadlineUnit:   "kgCO2e",
		CycleCount:     in.CyclesCompleted,
		MessageKey:     "impact.share.personal",
	}
	for _, e := range in.Equivalences {
		if matchesAny(e.Name, treesSourceHints) {
			if e.Factor > 0 {
				amount := in.UserCarbonReductionKg / e.Factor
				if !math.IsInf(amount, 1) && !math.IsNaN(amount) {
					tagline.TreesPlanted = round1(amount)
				}
			}
			break
		}
	}
	view.ShareTagline = tagline
	return view, nil
}

// matchesAny reports whether s contains any of the given substrings. UTF-8
// aware (Chinese + English operator naming), and it avoids a per-hint
// allocation by using strings.Contains.
func matchesAny(s string, subs []string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// containsFold is a tiny ASCII case-insensitive substring helper (avoids a
// strings.ToLower allocation on the hot path and keeps the helper surface
// minimal — mirrors fmt.go's itoa/ftoa style).
func containsFold(s, sub string) bool {
	if len(sub) == 0 {
		return true
	}
	for i := 0; i+len(sub) <= len(s); i++ {
		match := true
		for j := 0; j < len(sub); j++ {
			a := s[i+j]
			if a >= 'A' && a <= 'Z' {
				a += 'a' - 'A'
			}
			b := sub[j]
			if b >= 'A' && b <= 'Z' {
				b += 'a' - 'A'
			}
			if a != b {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}
