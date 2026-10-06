package engagement

import (
	"math"
	"testing"
)

// F5 personal-impact panel: strict, mutation-targeting tests. Negative cases
// hit the guard branches (negative reduction, zero-factor division guard, cap),
// not just the happy path (project test-integrity rule).

func TestBuildPersonalImpact_Happy(t *testing.T) {
	view, err := BuildPersonalImpact(PersonalImpactInput{
		UserCarbonReductionKg: 12.4,
		TotalRecycledKg:       30,
		CyclesCompleted:       8,
		BadgeLevel:            "SILVER",
		StreakDays:            5,
		Equivalences: []UserEquivalenceRow{
			{Name: "树木固碳", Unit: "棵", Factor: 18.9, SourceName: "GreenLife", SourceURL: "https://example.com/tree", Version: "1"},
			{Name: "手机充电", Unit: "次", Factor: 0.05, SourceName: "EPA", SourceURL: "https://example.com/charge", Version: "2"},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if view.CarbonReductionKg != 12.4 {
		t.Errorf("carbon = %v, want 12.4", view.CarbonReductionKg)
	}
	if view.CyclesCompleted != 8 || view.BadgeLevel != "SILVER" || view.StreakDays != 5 {
		t.Errorf("carry-through fields wrong: %+v", view)
	}
	// Equivalences sorted desc by amount: phone-charge (12.4/0.05=248) before
	// trees (12.4/18.9≈0.656).
	if len(view.Equivalences) != 2 {
		t.Fatalf("want 2 equivalences, got %d", len(view.Equivalences))
	}
	if view.Equivalences[0].Name != "手机充电" {
		t.Errorf("top anchor should be phone-charge (largest amount), got %q", view.Equivalences[0].Name)
	}
	if view.Equivalences[0].Amount != 248.0 {
		t.Errorf("phone amount = %v, want 248", view.Equivalences[0].Amount)
	}
	// Source citation forwarded (anti-greenwashing lever).
	if view.Equivalences[0].SourceURL != "https://example.com/charge" {
		t.Errorf("source citation lost: %+v", view.Equivalences[0])
	}
	// Share tagline lead number rounded to 1 decimal; trees anchor picked.
	if view.ShareTagline.HeadlineNumber != 12.4 {
		t.Errorf("headline = %v, want 12.4", view.ShareTagline.HeadlineNumber)
	}
	if math.Abs(view.ShareTagline.TreesPlanted-0.7) > 1e-9 {
		t.Errorf("trees = %v, want ~0.7 (12.4/18.9 rounded to 1dp)", view.ShareTagline.TreesPlanted)
	}
	if view.ShareTagline.MessageKey != "impact.share.personal" {
		t.Errorf("message key = %q", view.ShareTagline.MessageKey)
	}
}

func TestBuildPersonalImpact_RejectsNegativeReduction(t *testing.T) {
	// Mutation target: a negative reduction must be a hard error, never a
	// rendered "-X kg" lie.
	_, err := BuildPersonalImpact(PersonalImpactInput{UserCarbonReductionKg: -1})
	if err == nil {
		t.Fatal("negative carbon reduction must be rejected, got nil error")
	}
}

func TestBuildPersonalImpact_DropsZeroFactor(t *testing.T) {
	// Division guard: a zero factor row is dropped, not rendered as inf/NaN.
	view, err := BuildPersonalImpact(PersonalImpactInput{
		UserCarbonReductionKg: 10,
		Equivalences: []UserEquivalenceRow{
			{Name: "broken", Unit: "u", Factor: 0},
			{Name: "negative", Unit: "u", Factor: -5},
			{Name: "ok", Unit: "u", Factor: 2},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(view.Equivalences) != 1 {
		t.Fatalf("want only the valid row kept, got %d", len(view.Equivalences))
	}
	if view.Equivalences[0].Name != "ok" || view.Equivalences[0].Amount != 5.0 {
		t.Errorf("valid row wrong: %+v", view.Equivalences[0])
	}
}

func TestBuildPersonalImpact_CapsEquivalences(t *testing.T) {
	// A huge reference table is capped at the top-8 relatable anchors.
	rows := make([]UserEquivalenceRow, 0, 12)
	for i := 1; i <= 12; i++ {
		rows = append(rows, UserEquivalenceRow{Name: "E" + string(rune('A'+i)), Unit: "u", Factor: float64(i)})
	}
	view, err := BuildPersonalImpact(PersonalImpactInput{UserCarbonReductionKg: 100, Equivalences: rows})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(view.Equivalences) != 8 {
		t.Errorf("want cap of 8, got %d", len(view.Equivalences))
	}
	// The largest amount (factor 1 -> 100) must be first.
	if view.Equivalences[0].Amount != 100.0 {
		t.Errorf("top anchor amount = %v, want 100", view.Equivalences[0].Amount)
	}
}

func TestBuildPersonalImpact_NoEquivalences(t *testing.T) {
	// No reference rows: panel still builds, equivalences empty, no tree line.
	view, err := BuildPersonalImpact(PersonalImpactInput{UserCarbonReductionKg: 5})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(view.Equivalences) != 0 {
		t.Errorf("want no equivalences, got %d", len(view.Equivalences))
	}
	if view.ShareTagline.TreesPlanted != 0 {
		t.Errorf("trees should be 0 (omitempty), got %v", view.ShareTagline.TreesPlanted)
	}
}

func TestBuildPersonalImpact_HighRounding(t *testing.T) {
	// Rounding guard: headline rounds 12.44 to 12.4, not to 12.
	view, err := BuildPersonalImpact(PersonalImpactInput{UserCarbonReductionKg: 12.44})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if view.ShareTagline.HeadlineNumber != 12.4 {
		t.Errorf("headline = %v, want 12.4", view.ShareTagline.HeadlineNumber)
	}
}
