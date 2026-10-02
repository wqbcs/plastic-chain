package scenario

import (
	"testing"
)

func TestNewScenarioService(t *testing.T) {
	svc := NewScenarioService()
	if svc == nil {
		t.Fatal("expected non-nil service")
	}
}

func TestListScenarios(t *testing.T) {
	svc := NewScenarioService()
	scenarios, err := svc.ListScenarios(1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(scenarios) != 5 {
		t.Errorf("expected 5 scenarios, got %d", len(scenarios))
	}
}

func TestGetActivities_GreenTravel(t *testing.T) {
	svc := NewScenarioService()
	activities, err := svc.GetActivities(ScenarioGreenTravel)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(activities) != 5 {
		t.Errorf("expected 5 green travel activities, got %d", len(activities))
	}
}

func TestGetActivities_Recycling(t *testing.T) {
	svc := NewScenarioService()
	activities, err := svc.GetActivities(ScenarioRecycling)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(activities) != 5 {
		t.Errorf("expected 5 recycling activities, got %d", len(activities))
	}
}

func TestGetActivities_Office(t *testing.T) {
	svc := NewScenarioService()
	activities, err := svc.GetActivities(ScenarioOffice)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(activities) != 3 {
		t.Errorf("expected 3 office activities, got %d", len(activities))
	}
}

func TestGetActivities_HomeEnergy(t *testing.T) {
	svc := NewScenarioService()
	activities, err := svc.GetActivities(ScenarioHomeEnergy)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(activities) != 3 {
		t.Errorf("expected 3 home energy activities, got %d", len(activities))
	}
}

func TestGetActivities_Consumption(t *testing.T) {
	svc := NewScenarioService()
	activities, err := svc.GetActivities(ScenarioConsumption)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(activities) != 4 {
		t.Errorf("expected 4 consumption activities, got %d", len(activities))
	}
}

func TestRecordActivity_GreenTravel(t *testing.T) {
	svc := NewScenarioService()
	record, err := svc.RecordActivity(1, ScenarioGreenTravel, "SUBWAY", 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if record.CarbonKg != 0.54 {
		t.Errorf("expected 0.54 kgCO2, got %f", record.CarbonKg)
	}
	if record.TotalKg != 0.54 {
		t.Errorf("expected total 0.54 kgCO2, got %f", record.TotalKg)
	}
}

func TestRecordActivity_Recycling(t *testing.T) {
	svc := NewScenarioService()
	record, err := svc.RecordActivity(1, ScenarioRecycling, "PLASTIC_BOTTLE", 5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if record.CarbonKg != 12.6 {
		t.Errorf("expected 12.6 kgCO2, got %f", record.CarbonKg)
	}
}

func TestRecordActivity_Office(t *testing.T) {
	svc := NewScenarioService()
	record, err := svc.RecordActivity(1, ScenarioOffice, "DOUBLE_SIDED", 100)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if record.CarbonKg != 0.5 {
		t.Errorf("expected 0.5 kgCO2, got %f", record.CarbonKg)
	}
}

func TestRecordActivity_HomeEnergy(t *testing.T) {
	svc := NewScenarioService()
	record, err := svc.RecordActivity(1, ScenarioHomeEnergy, "SOLAR_PANEL", 100)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if record.CarbonKg != 58.35 {
		t.Errorf("expected 58.35 kgCO2, got %f", record.CarbonKg)
	}
}

func TestRecordActivity_Consumption(t *testing.T) {
	svc := NewScenarioService()
	record, err := svc.RecordActivity(1, ScenarioConsumption, "ZERO_WASTE_MEAL", 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if record.CarbonKg != 5.0 {
		t.Errorf("expected 5.0 kgCO2, got %f", record.CarbonKg)
	}
}

func TestRecordActivity_InvalidScenario(t *testing.T) {
	svc := NewScenarioService()
	_, err := svc.RecordActivity(1, Scenario("INVALID"), "SOME_CODE", 1)
	if err == nil {
		t.Fatal("expected error for invalid scenario")
	}
}

func TestRecordActivity_InvalidActivity(t *testing.T) {
	svc := NewScenarioService()
	_, err := svc.RecordActivity(1, ScenarioGreenTravel, "INVALID_CODE", 1)
	if err == nil {
		t.Fatal("expected error for invalid activity")
	}
}

func TestGetProgress_NewUser(t *testing.T) {
	svc := NewScenarioService()
	progress, err := svc.GetProgress(999, ScenarioGreenTravel)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if progress.TotalCarbonKg != 0 {
		t.Errorf("expected 0 kgCO2 for new user, got %f", progress.TotalCarbonKg)
	}
}

func TestGetProgress_AfterRecording(t *testing.T) {
	svc := NewScenarioService()
	_, err := svc.RecordActivity(1, ScenarioGreenTravel, "SUBWAY", 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	progress, err := svc.GetProgress(1, ScenarioGreenTravel)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if progress.TotalCarbonKg != 0.54 {
		t.Errorf("expected 0.54 kgCO2, got %f", progress.TotalCarbonKg)
	}
	if progress.TotalActivities != 1 {
		t.Errorf("expected 1 activity, got %d", progress.TotalActivities)
	}
}

func TestScenarioConstants(t *testing.T) {
	if ScenarioGreenTravel != "GREEN_TRAVEL" {
		t.Errorf("expected GREEN_TRAVEL, got %s", ScenarioGreenTravel)
	}
	if ScenarioRecycling != "RECYCLING" {
		t.Errorf("expected RECYCLING, got %s", ScenarioRecycling)
	}
	if ScenarioOffice != "OFFICE" {
		t.Errorf("expected OFFICE, got %s", ScenarioOffice)
	}
	if ScenarioHomeEnergy != "HOME_ENERGY" {
		t.Errorf("expected HOME_ENERGY, got %s", ScenarioHomeEnergy)
	}
	if ScenarioConsumption != "CONSUMPTION" {
		t.Errorf("expected CONSUMPTION, got %s", ScenarioConsumption)
	}
}

func TestActivity_Factors(t *testing.T) {
	svc := NewScenarioService()
	activities, err := svc.GetActivities(ScenarioGreenTravel)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	factorTests := []struct {
		code     string
		expected float64
	}{
		{"SUBWAY", 0.054},
		{"BUS", 0.089},
		{"SHARED_BIKE", 0.180},
		{"WALKING", 0.0},
		{"ELECTRIC_CAR", 0.050},
	}

	for _, tt := range factorTests {
		var found bool
		for _, a := range activities {
			if a.Code == tt.code {
				found = true
				if a.FactorValue != tt.expected {
					t.Errorf("%s: expected %f, got %f", tt.code, tt.expected, a.FactorValue)
				}
			}
		}
		if !found {
			t.Errorf("activity %s not found", tt.code)
		}
	}
}

func TestMultipleRecordings(t *testing.T) {
	svc := NewScenarioService()

	// Record multiple activities
	_, err := svc.RecordActivity(1, ScenarioRecycling, "PLASTIC_BOTTLE", 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_, err = svc.RecordActivity(1, ScenarioRecycling, "PLASTIC_BOTTLE", 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Check cumulative progress
	progress, err := svc.GetProgress(1, ScenarioRecycling)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Allow small floating point difference
	if progress.TotalCarbonKg < 7.55 || progress.TotalCarbonKg > 7.57 {
		t.Errorf("expected ~7.56 kgCO2, got %f", progress.TotalCarbonKg)
	}
	if progress.TotalActivities != 2 {
		t.Errorf("expected 2 activities, got %d", progress.TotalActivities)
	}
}

func BenchmarkRecordActivity(b *testing.B) {
	svc := NewScenarioService()
	for i := 0; i < b.N; i++ {
		svc.RecordActivity(1, ScenarioGreenTravel, "SUBWAY", 10)
	}
}
