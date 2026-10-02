package gamification

import (
	"testing"
	"time"
)

func TestNewPlanetService(t *testing.T) {
	svc := NewPlanetService()
	if svc == nil {
		t.Fatal("expected non-nil service")
	}
}

func TestListPlanets(t *testing.T) {
	svc := NewPlanetService()
	state, err := svc.ListPlanets(1, 25)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if state.UserID != 1 {
		t.Errorf("expected user_id 1, got %d", state.UserID)
	}
	if state.TotalUnlocked != 1 {
		t.Errorf("expected 1 unlocked planet, got %d", state.TotalUnlocked)
	}
	if state.NextPlanetKg != 30 {
		t.Errorf("expected next planet at 30kg, got %f", state.NextPlanetKg)
	}
}

func TestListPlanets_AllUnlocked(t *testing.T) {
	svc := NewPlanetService()
	state, err := svc.ListPlanets(1, 3000)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if state.TotalUnlocked != 8 {
		t.Errorf("expected 8 unlocked planets, got %d", state.TotalUnlocked)
	}
}

func TestListPlanets_NoneUnlocked(t *testing.T) {
	svc := NewPlanetService()
	state, err := svc.ListPlanets(1, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if state.TotalUnlocked != 0 {
		t.Errorf("expected 0 unlocked planets, got %d", state.TotalUnlocked)
	}
	if state.NextPlanetKg != 10 {
		t.Errorf("expected next planet at 10kg, got %f", state.NextPlanetKg)
	}
}

func TestGetNextPlanet(t *testing.T) {
	svc := NewPlanetService()
	planet, err := svc.GetNextPlanet(25)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if planet.Code != "VENUS" {
		t.Errorf("expected VENUS, got %s", planet.Code)
	}
}

func TestGetNextPlanet_AllUnlocked(t *testing.T) {
	svc := NewPlanetService()
	_, err := svc.GetNextPlanet(3000)
	if err == nil {
		t.Fatal("expected error when all planets unlocked")
	}
}

func TestCalculateProgress(t *testing.T) {
	svc := NewPlanetService()
	
	// 50% progress
	progress := svc.CalculateProgress(50, 100)
	if progress != 50 {
		t.Errorf("expected 50%%, got %f", progress)
	}
	
	// 100% progress
	progress = svc.CalculateProgress(100, 100)
	if progress != 100 {
		t.Errorf("expected 100%%, got %f", progress)
	}
	
	// Over 100% (should be clamped)
	progress = svc.CalculateProgress(150, 100)
	if progress != 100 {
		t.Errorf("expected 100%% (clamped), got %f", progress)
	}
	
	// Zero target
	progress = svc.CalculateProgress(10, 0)
	if progress != 100 {
		t.Errorf("expected 100%%, got %f", progress)
	}
}

func TestPlanet_Weights(t *testing.T) {
	svc := NewPlanetService()
	state, err := svc.ListPlanets(1, 50)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	
	// Earth should be unlocked at 50kg
	earthFound := false
	for _, p := range state.Planets {
		if p.Code == "EARTH" {
			earthFound = true
			if !p.IsUnlocked {
				t.Error("expected Earth to be unlocked")
			}
			if p.RewardPoints != 500 {
				t.Errorf("expected 500 points, got %d", p.RewardPoints)
			}
		}
	}
	if !earthFound {
		t.Error("Earth planet not found")
	}
}

func TestPlanet_Order(t *testing.T) {
	svc := NewPlanetService()
	state, err := svc.ListPlanets(1, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	
	// Check that planets are ordered correctly
	if len(state.Planets) != 8 {
		t.Errorf("expected 8 planets, got %d", len(state.Planets))
	}
	
	for i, p := range state.Planets {
		if p.Order != i+1 {
			t.Errorf("planet %d: expected order %d, got %d", i, i+1, p.Order)
		}
	}
}

func TestNewTaskService(t *testing.T) {
	svc := NewTaskService()
	if svc == nil {
		t.Fatal("expected non-nil service")
	}
}

func TestListActiveTasks(t *testing.T) {
	svc := NewTaskService()
	tasks, err := svc.ListActive()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tasks) == 0 {
		t.Error("expected at least one active task")
	}
}

func TestGetDailyTasks(t *testing.T) {
	svc := NewTaskService()
	tasks, err := svc.GetDailyTasks()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tasks) != 5 {
		t.Errorf("expected 5 daily tasks, got %d", len(tasks))
	}
	for _, task := range tasks {
		if task.TaskType != "DAILY" {
			t.Errorf("expected DAILY task, got %s", task.TaskType)
		}
	}
}

func TestGetWeeklyTasks(t *testing.T) {
	svc := NewTaskService()
	tasks, err := svc.GetWeeklyTasks()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tasks) != 3 {
		t.Errorf("expected 3 weekly tasks, got %d", len(tasks))
	}
	for _, task := range tasks {
		if task.TaskType != "WEEKLY" {
			t.Errorf("expected WEEKLY task, got %s", task.TaskType)
		}
	}
}

func TestUpdateProgress_Completed(t *testing.T) {
	svc := NewTaskService()
	progress, err := svc.UpdateProgress(1, 1, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !progress.Completed {
		t.Error("expected task to be completed")
	}
}

func TestUpdateProgress_NotCompleted(t *testing.T) {
	svc := NewTaskService()
	progress, err := svc.UpdateProgress(1, 2, 0.5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if progress.Completed {
		t.Error("expected task not to be completed")
	}
	if progress.Percent != 50 {
		t.Errorf("expected 50%%, got %f", progress.Percent)
	}
}

func TestGetProgress_NotFound(t *testing.T) {
	svc := NewTaskService()
	_, err := svc.GetProgress(1, 999, now(), now())
	if err == nil {
		t.Fatal("expected error for nonexistent task")
	}
}

func now() time.Time {
	return time.Now()
}
