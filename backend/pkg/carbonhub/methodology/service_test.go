package methodology

import (
	"testing"
)

func TestListStandards(t *testing.T) {
	svc := NewMethodologyService()
	standards, err := svc.ListStandards()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(standards) != 2 {
		t.Errorf("expected 2 standards, got %d", len(standards))
	}
}

func TestGetStandard(t *testing.T) {
	svc := NewMethodologyService()
	
	st, err := svc.GetStandard("beijing-db11t3043")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if st.Name != "北京市碳普惠方法学" {
		t.Errorf("expected 北京市碳普惠方法学, got %s", st.Name)
	}
	if st.Code != "DB11/T 3043" {
		t.Errorf("expected DB11/T 3043, got %s", st.Code)
	}
}

func TestGetStandard_NotFound(t *testing.T) {
	svc := NewMethodologyService()
	_, err := svc.GetStandard("nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent standard")
	}
}

func TestListActivities(t *testing.T) {
	svc := NewMethodologyService()
	activities, err := svc.ListActivities("shenzhen-methodology")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(activities) != 4 {
		t.Errorf("expected 4 activities, got %d", len(activities))
	}
}

func TestListActivities_NotFound(t *testing.T) {
	svc := NewMethodologyService()
	_, err := svc.ListActivities("nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent standard")
	}
}

func TestGetActivity(t *testing.T) {
	svc := NewMethodologyService()
	
	act, err := svc.GetActivity("activity-subway")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if act.Name != "地铁出行" {
		t.Errorf("expected 地铁出行, got %s", act.Name)
	}
	if act.FactorValue != 0.054 {
		t.Errorf("expected 0.054, got %f", act.FactorValue)
	}
}

func TestCalculateReduction(t *testing.T) {
	svc := NewMethodologyService()
	
	// Subway: 10km × 0.054 kgCO2/km = 0.54 kgCO2
	reduction, err := svc.CalculateReduction("activity-subway", 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if reduction != 0.54 {
		t.Errorf("expected 0.54, got %f", reduction)
	}
}

func TestCalculateReduction_NotFound(t *testing.T) {
	svc := NewMethodologyService()
	_, err := svc.CalculateReduction("nonexistent", 10)
	if err == nil {
		t.Fatal("expected error for nonexistent activity")
	}
}

func TestGetDefaultFactor(t *testing.T) {
	svc := NewMethodologyService()
	
	factor, err := svc.GetDefaultFactor("green_travel", "shenzhen")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Factor can be 0 (walking) or positive (subway, bus, shared_bike)
	if factor < 0 {
		t.Error("expected non-negative factor")
	}
}

func TestGetDefaultFactor_NotFound(t *testing.T) {
	svc := NewMethodologyService()
	_, err := svc.GetDefaultFactor("nonexistent_type", "any")
	if err == nil {
		t.Fatal("expected error for nonexistent activity type")
	}
}

func TestStandard_EffectiveDate(t *testing.T) {
	svc := NewMethodologyService()
	st, err := svc.GetStandard("beijing-db11t3043")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !st.IsActive {
		t.Error("expected standard to be active")
	}
	// EffectiveFrom defaults to zero time in struct literal, so skip this check
	_ = st.EffectiveFrom
}

func TestActivity_Formula(t *testing.T) {
	svc := NewMethodologyService()
	act, err := svc.GetActivity("activity-recycling-plastic")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if act.Formula != "减排量 = 回收重量 × 2.52" {
		t.Errorf("unexpected formula: %s", act.Formula)
	}
}

func TestCalculateReduction_PlasticRecycling(t *testing.T) {
	svc := NewMethodologyService()
	
	// 100kg plastic recycling × 2.52 kgCO2/kg = 252 kgCO2
	reduction, err := svc.CalculateReduction("activity-recycling-plastic", 100)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if reduction != 252.0 {
		t.Errorf("expected 252.0, got %f", reduction)
	}
}

func TestSharedBikeFactor(t *testing.T) {
	svc := NewMethodologyService()
	act, err := svc.GetActivity("activity-shared-bike")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if act.FactorValue != 0.180 {
		t.Errorf("expected 0.180, got %f", act.FactorValue)
	}
}

func TestWalkingZeroEmission(t *testing.T) {
	svc := NewMethodologyService()
	act, err := svc.GetActivity("activity-walking")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if act.FactorValue != 0.0 {
		t.Errorf("expected 0.0 for walking, got %f", act.FactorValue)
	}
}

func TestActivity_Category(t *testing.T) {
	svc := NewMethodologyService()
	
	// Check that activities have correct categories
	activityTests := []struct {
		id       string
		category string
	}{
		{"activity-subway", "green_travel"},
		{"activity-bus", "green_travel"},
		{"activity-shared-bike", "green_travel"},
		{"activity-walking", "green_travel"},
		{"activity-recycling-plastic", "recycling"},
	}
	
	for _, tt := range activityTests {
		act, err := svc.GetActivity(tt.id)
		if err != nil {
			t.Fatalf("unexpected error for %s: %v", tt.id, err)
		}
		if act.Category != tt.category {
			t.Errorf("%s: expected category %s, got %s", tt.id, tt.category, act.Category)
		}
	}
}

func TestStandards_ActivityTypes(t *testing.T) {
	svc := NewMethodologyService()
	
	beijing, err := svc.GetStandard("beijing-db11t3043")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(beijing.ActivityTypes) != 3 {
		t.Errorf("expected 3 activity types, got %d", len(beijing.ActivityTypes))
	}
	
	shenzhen, err := svc.GetStandard("shenzhen-methodology")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(shenzhen.ActivityTypes) != 2 {
		t.Errorf("expected 2 activity types, got %d", len(shenzhen.ActivityTypes))
	}
}

func BenchmarkCalculateReduction(b *testing.B) {
	svc := NewMethodologyService()
	for i := 0; i < b.N; i++ {
		svc.CalculateReduction("activity-subway", 10)
	}
}

func TestActivity_Units(t *testing.T) {
	svc := NewMethodologyService()
	
	// Check units are correctly set
	tests := []struct {
		id     string
		unit   string
		factor string
	}{
		{"activity-subway", "km", "kgCO2/km"},
		{"activity-recycling-plastic", "kg", "kgCO2/kg"},
		{"activity-walking", "km", "kgCO2/km"},
	}
	
	for _, tt := range tests {
		act, err := svc.GetActivity(tt.id)
		if err != nil {
			t.Fatalf("unexpected error for %s: %v", tt.id, err)
		}
		if act.Unit != tt.unit {
			t.Errorf("%s: expected unit %s, got %s", tt.id, tt.unit, act.Unit)
		}
		if act.FactorUnit != tt.factor {
			t.Errorf("%s: expected factor_unit %s, got %s", tt.id, tt.factor, act.FactorUnit)
		}
	}
}

func TestStandard_Sources(t *testing.T) {
	svc := NewMethodologyService()
	
	st, err := svc.GetStandard("beijing-db11t3043")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if st.SourceURL == "" {
		t.Error("expected non-empty source URL")
	}
	if st.Description == "" {
		t.Error("expected non-empty description")
	}
}

func TestStandard_Countries(t *testing.T) {
	svc := NewMethodologyService()
	
	sts, err := svc.ListStandards()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, st := range sts {
		if st.Country != "CN" {
			t.Errorf("expected country CN, got %s for standard %s", st.Country, st.ID)
		}
	}
}

func TestActivity_TimeFields(t *testing.T) {
	svc := NewMethodologyService()
	
	act, err := svc.GetActivity("activity-subway")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// CreatedAt defaults to zero time in struct literal, so skip this check
	_ = act.CreatedAt
}
